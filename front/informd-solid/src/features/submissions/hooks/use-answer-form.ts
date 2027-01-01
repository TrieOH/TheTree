import {
  Schema,
  createSchema,
  getFieldErrors,
  refine,
} from "@trieoh/front-core-solid";
import { toast } from "@trieoh/ui-solid";
import { createMemo, createSignal, untrack } from "solid-js";
import type { SubmitRequest } from "@trieoh/informd-api/schemas";
import { answerPath, answerValue, isEmpty } from "../model/answer-path";
import type { FieldI } from "@/features/fields/model";
import { isValidPhone, isValidUrl } from "@/shared/lib/helpers/mask";
import { errorMessage } from "@/shared/lib/query-client";
import { submitFormFn, uploadAnswerFile } from "../api";
import type {
  FieldAnswerableI,
  FormAnswerableI,
  StepAnswerableI,
} from "../model";

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

/** A filled-in string of the given field type that fails `check` is invalid. */
const formatRule =
  (field: FieldI, type: string, check: (value: string) => boolean) =>
  (val: unknown) =>
    field.type !== type ||
    isEmpty(val) ||
    typeof val !== "string" ||
    check(val);

/**
 * One field's rules. At most one of them can fail for a value (required only
 * looks at empty values, the format rules only at filled-in strings).
 */
function fieldSchema(field: FieldI) {
  return Schema.Unknown.pipe(
    refine((val) => !(field.required && isEmpty(val)), {
      message: "This field is required",
    }),
    refine(
      formatRule(field, "email", (v) => EMAIL_RE.test(v)),
      { message: "Invalid email" },
    ),
    refine(formatRule(field, "url", isValidUrl), { message: "Invalid URL" }),
    refine(formatRule(field, "phone", isValidPhone), {
      message: "Invalid phone number",
    }),
  );
}

/** The schema of one step: a struct keyed by field id. */
function stepSchema(fields: FieldAnswerableI[]) {
  const shape: Record<string, ReturnType<typeof fieldSchema>> = {};
  for (const f of fields) shape[f.field.id] = fieldSchema(f.field);
  return createSchema(Schema.Struct(shape));
}

/** Initial answers: each field's default value, unwrapped from `{ value }`. */
function defaultValues(steps: StepAnswerableI[]): Record<string, unknown> {
  const defaults: Record<string, unknown> = {};
  for (const f of steps.flatMap((s) => s.fields)) {
    let val: unknown = f.field.default_value;
    if (val && typeof val === "object" && "value" in val) {
      val = (val as { value: unknown }).value;
    }

    if (f.field.type === "select") {
      defaults[f.field.id] = Array.isArray(val)
        ? val
        : val
          ? [String(val)]
          : [];
    } else if (f.field.type === "bool") {
      defaults[f.field.id] = val ?? false;
    } else if (val !== undefined && val !== null && val !== "") {
      defaults[f.field.id] = val;
    }
  }
  return defaults;
}

/**
 * State of the public multi-step form: the current step, the answers, per-step
 * validation, navigation and submission. `form` is the loaded answerable form.
 */
export function useAnswerForm(
  formId: () => string,
  form: () => FormAnswerableI,
) {
  const [formData, setFormData] = createSignal<Record<string, unknown>>(
    untrack(() => defaultValues(form().steps)),
  );
  const steps = createMemo(() => answerPath(form().steps, formData()));

  const fieldsByStep = createMemo(
    () => {
      const map: Record<string, FieldAnswerableI[]> = {};
      for (const s of steps()) map[s.step.id] = s.fields;
      return map;
    },
    { name: "answerForm.fieldsByStep" },
  );

  const [currentStepIndex, setCurrentStepIndex] = createSignal(0);
  const [errors, setErrors] = createSignal<Record<string, string>>({});
  const [submitting, setSubmitting] = createSignal(false);
  const [submitted, setSubmitted] = createSignal(
    untrack(() => form().alreadyAnswered),
  );
  const idempotencyKey = crypto.randomUUID();

  const setFieldValue = (fieldId: string, value: unknown) => {
    setFormData((prev) => ({ ...prev, [fieldId]: value }));
    setErrors((prev) => ({ ...prev, [fieldId]: "" }));
  };

  const currentStep = () =>
    steps()[currentStepIndex()] as StepAnswerableI | undefined;

  const totalStepsCount = createMemo(
    () => {
      const all = steps();
      const last = all.at(-1);
      const lastStepHasFields = last
        ? fieldsByStep()[last.step.id].length > 0
        : false;
      return all.length + (lastStepHasFields ? 1 : 0);
    },
    { name: "answerForm.totalStepsCount" },
  );

  // A step without fields doubles as the review step (as in the React app).
  const isReviewStep = () => {
    const step = currentStep();
    return (
      currentStepIndex() >= steps().length ||
      (step !== undefined && fieldsByStep()[step.step.id].length === 0)
    );
  };

  const validateStep = (): boolean => {
    const step = currentStep();
    if (isReviewStep() || !step) return true;

    const stepFields = fieldsByStep()[step.step.id];
    const data = formData();
    const input: Record<string, unknown> = {};
    for (const f of stepFields) input[f.field.id] = data[f.field.id];

    const result = stepSchema(stepFields).safeParse(input);
    const newErrors = getFieldErrors<Record<string, unknown>>(result) as Record<
      string,
      string
    >;
    setErrors(newErrors);
    return Object.keys(newErrors).length === 0;
  };

  const goNext = () => {
    if (!validateStep()) {
      toast.error("Please fill in all required fields.");
      return;
    }
    setCurrentStepIndex((prev) => Math.min(prev + 1, totalStepsCount() - 1));
  };

  const goBack = () => {
    setCurrentStepIndex((prev) => Math.max(prev - 1, 0));
  };

  const submit = async () => {
    if (!validateStep()) {
      toast.error("Please fill in all required fields.");
      return;
    }
    if (submitting() || submitted()) return;
    setSubmitting(true);

    try {
      const data = formData();
      const allFields = steps().flatMap((s) => s.fields);
      const emailField = allFields.find((f) => f.field.type === "email");
      const email = emailField
        ? (data[emailField.field.id] as string | undefined)
        : undefined;

      const answers: Record<string, unknown> = {};
      for (const field of allFields) {
        const id = field.field.id;
        const raw = answerValue(field, data[id]);
        if (raw === undefined) continue;
        answers[id] =
          raw instanceof File
            ? [await uploadAnswerFile(formId(), form().version, id, raw)]
            : raw;
      }
      const params = new URLSearchParams(window.location.search);
      const hidden = Object.fromEntries(
        form().hidden.flatMap(({ key }) => {
          const value = params.get(key);
          return value === null ? [] : [[key, value]];
        }),
      );
      await submitFormFn(formId(), {
        version: form().version,
        email: form().settings.anonymous ? undefined : email,
        // Orval describes raw JSON as an object, but each answer can be a scalar or list.
        answers: answers as SubmitRequest["answers"],
        idempotency_key: idempotencyKey,
        hidden,
      });

      setSubmitting(false);
      setSubmitted(true);
      toast.success("Form submitted successfully!");
    } catch (err: unknown) {
      setSubmitting(false);
      toast.error(errorMessage(err, "Error submitting form"));
    }
  };

  return {
    steps,
    fields: fieldsByStep,
    currentStepIndex,
    formData,
    errors,
    submitting,
    submitted,
    isReviewStep,
    totalStepsCount,
    setFieldValue,
    goNext,
    goBack,
    submit,
  };
}

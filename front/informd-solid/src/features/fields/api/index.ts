import type { SaveDraftRequestPagesItemQuestionsItem as Question } from "@trieoh/informd-api/schemas";
import { changeDraft, draftPage, readDraft } from "@/features/forms/api/draft";
import { fieldView, selectView } from "@/features/forms/model/draft-view";
import type {
  CreateFieldRequestI,
  CreateFieldSelectConfigRequestI,
  FieldUpdateI,
} from "../model";

export const fieldKeys = {
  byStep: (form: string, step: string) =>
    ["forms", form, "steps", step, "fields"] as const,
  selectConfig: (field: string, form: string, step: string) =>
    ["forms", form, "steps", step, "fields", field, "select_config"] as const,
};

function selectConfig(
  data: CreateFieldSelectConfigRequestI,
  previous?: Question["select"],
): NonNullable<Question["select"]> {
  const values: unknown =
    typeof data.options === "string"
      ? data.options
          .split("\n")
          .map((line) => line.trim())
          .filter(Boolean)
      : data.options;
  if (!Array.isArray(values)) throw new Error("Invalid select options");
  const used = new Set<string>();
  return {
    ...previous,
    multiple: data.behaviour.endsWith("checkbox"),
    display: data.behaviour.startsWith("dropdown") ? "dropdown" : "list",
    options: values.map((option) => {
      const label = typeof option === "string" ? option : option?.label;
      if (typeof label !== "string") throw new Error("Invalid option label");
      const old = previous?.options.find(
        ({ id, label: oldLabel }) =>
          !used.has(id) && (id === option?.value || oldLabel === label),
      );
      if (old) used.add(old.id);
      return { id: old?.id ?? "", label };
    }),
  };
}

function questionOf(data: CreateFieldRequestI, old?: Question): Question {
  const type =
    data.type === "string"
      ? "text"
      : data.type === "int"
        ? "integer"
        : data.type === "float"
          ? "number"
          : data.type === "bool"
            ? "boolean"
            : data.type;
  return {
    ...old,
    id: old?.id ?? crypto.randomUUID(),
    key: data.key,
    title: data.title,
    description: data.description ?? undefined,
    required: data.required,
    type,
    default:
      data.default_value &&
      typeof data.default_value === "object" &&
      "value" in data.default_value
        ? data.default_value.value
        : data.default_value === ""
          ? undefined
          : data.default_value,
    placeholder:
      typeof data.placeholder === "string" ? data.placeholder : undefined,
    select:
      type === "select"
        ? data.select_config
          ? selectConfig(data.select_config, old?.select)
          : old?.select
        : undefined,
  };
}

export async function createFieldFn(
  data: CreateFieldRequestI,
  form: string,
  step: string,
) {
  let index = 0;
  const saved = await changeDraft(form, (draft) => {
    const page = draftPage(draft, step);
    index = Math.min(
      Math.max(0, data.position_hint - 1),
      page.questions.length,
    );
    page.questions.splice(index, 0, questionOf(data));
  });
  return fieldView(step, draftPage(saved, step).questions[index], index + 1);
}

export async function bulkEditFieldsFn(
  updates: FieldUpdateI[],
  form: string,
  step: string,
) {
  await changeDraft(form, (draft) => {
    const page = draftPage(draft, step);
    const positions = new Map(
      page.questions.map((question, index) => [question.id, index + 1]),
    );
    for (const update of updates) {
      const index = page.questions.findIndex((item) => item.id === update.id);
      if (index < 0)
        throw new Error("Question no longer exists. Reload the form.");
      page.questions[index] = questionOf(update, page.questions[index]);
      positions.set(update.id, update.position_hint);
    }
    page.questions.sort((a, b) => positions.get(a.id)! - positions.get(b.id)!);
  });
}

export async function deleteFieldFn(field: string, form: string, step: string) {
  await changeDraft(form, (draft) => {
    const page = draftPage(draft, step);
    page.questions = page.questions.filter((item) => item.id !== field);
  });
}

export const getAllStepFieldsFn = async (form: string, step: string) =>
  draftPage(await readDraft(form), step).questions.map((question, index) =>
    fieldView(step, question, index + 1),
  );

export const allStepsFieldsQueryOptions = (form: string, step: string) => ({
  queryKey: fieldKeys.byStep(form, step),
  queryFn: () => getAllStepFieldsFn(form, step),
});

export async function getFieldSelectConfigFn(
  field: string,
  form: string,
  step: string,
) {
  const select = draftPage(await readDraft(form), step).questions.find(
    (item) => item.id === field,
  )?.select;
  if (!select) throw new Error("Select configuration no longer exists.");
  return selectView(select);
}

export const allSelectConfigsQueryOptions = (
  field: string,
  form: string,
  step: string,
) => ({
  queryKey: fieldKeys.selectConfig(field, form, step),
  queryFn: () => getFieldSelectConfigFn(field, form, step),
});

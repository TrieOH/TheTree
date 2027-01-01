import type {
  AnswerableForm,
  AnswerableFormPagesItem,
  AnswerableFormPagesItemQuestionsItem,
} from "@trieoh/informd-api/schemas";
import type { FieldI, FieldSelectConfigI } from "@/features/fields/model";
import type { FormI } from "@/features/forms/model";
import type { RawJSON } from "@/shared/lib/raw-json";

// The steps model belongs to the form editor (features/steps); the generated
// `Step` is all this feature reads, so it is used directly.
export type SubmissionStepI = import("@/features/steps/model").StepI;

export interface AnswerI {
  field_id: string;
  answered_at: string;
  answer?: RawJSON;
}

export interface FullFormI {
  form: FormI;
  steps: FullStepI[];
}

export interface FullStepI {
  step: SubmissionStepI;
  fields: FullFieldI[] | null;
}

export interface FullFieldI {
  field: FieldI;
  answers: FullAnswerI[] | null;
}

export interface FullAnswerI {
  answer: AnswerI;
  responder: string;
}

export interface SubmissionSummaryI {
  responder: string;
  completed_at: string;
  step_id: string;
  answers: Record<string, RawJSON>;
}

/** Groups the per-field answers of a full form into one summary per responder, newest first. */
export function deriveSubmissions(fullForm: FullFormI): SubmissionSummaryI[] {
  const byResponder = new Map<string, FullAnswerI[]>();

  for (const step of fullForm.steps) {
    for (const field of step.fields ?? []) {
      for (const fa of field.answers ?? []) {
        const list = byResponder.get(fa.responder) ?? [];
        list.push(fa);
        byResponder.set(fa.responder, list);
      }
    }
  }

  const submissions: SubmissionSummaryI[] = [];

  for (const [responder, answers] of byResponder) {
    const timestamps = answers.map((a) =>
      new Date(a.answer.answered_at).getTime(),
    );
    const completedAt = new Date(Math.max(...timestamps)).toISOString();

    let lastStepId = "";
    let maxPosition = -1;

    for (const step of fullForm.steps) {
      const hasAny = (step.fields ?? []).some((f) =>
        (f.answers ?? []).some(
          (a) =>
            a.responder === responder &&
            a.answer.answer !== undefined &&
            a.answer.answer !== "",
        ),
      );
      if (hasAny && step.step.position_hint > maxPosition) {
        maxPosition = step.step.position_hint;
        lastStepId = step.step.id;
      }
    }

    const answerMap: Record<string, RawJSON> = {};
    for (const a of answers) {
      if (a.answer.field_id && a.answer.answer !== undefined) {
        answerMap[a.answer.field_id] = a.answer.answer;
      }
    }

    submissions.push({
      responder,
      completed_at: completedAt,
      step_id: lastStepId,
      answers: answerMap,
    });
  }

  return submissions.sort(
    (a, b) =>
      new Date(b.completed_at).getTime() - new Date(a.completed_at).getTime(),
  );
}

// Answer

export interface FieldAnswerableI {
  field: FieldI;
  showIf?: AnswerableFormPagesItemQuestionsItem["show_if"];
  field_select_config?: FieldSelectConfigI;
}

export interface StepAnswerableI {
  step: SubmissionStepI;
  next?: AnswerableFormPagesItem["next"];
  paths?: AnswerableFormPagesItem["paths"];
  fields: FieldAnswerableI[];
}

export interface FormAnswerableI {
  version: number;
  alreadyAnswered: boolean;
  settings: AnswerableForm["settings"];
  hidden: NonNullable<AnswerableForm["hidden"]>;
  steps: StepAnswerableI[];
}

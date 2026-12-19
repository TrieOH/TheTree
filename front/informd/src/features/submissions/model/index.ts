import type {
  Answer,
  SubmitAnswer,
  SubmitRequest,
} from "@trieoh/informd-api/schemas";
import * as z from "zod";
import type { FieldI, FieldSelectConfigI } from "#/features/fields/model";
import type { FormI } from "#/features/forms/model";
import type { StepI } from "#/features/steps/model";
import type { RawJSON } from "#/shared/lib/raw-json";

export const answerSchema = z.object({
  field_id: z.string(),
  answer: z.any(),
}) satisfies z.ZodType<AnswerCreateI>;

export interface AnswerCreateI extends Omit<SubmitAnswer, "answer"> {
  answer: RawJSON;
}

export const submitRequestSchema = z.object({
  email: z.email().optional().or(z.literal("")),
  answers: z.array(answerSchema),
}) satisfies z.ZodType<SubmitRequestI>;

export interface SubmitRequestI extends Omit<SubmitRequest, "answers"> {
  answers?: AnswerCreateI[];
}

export interface AnswerI extends Omit<Answer, "answer"> {
  answer?: RawJSON;
}

export interface FullFormI {
  form: FormI;
  steps: FullStepI[];
}

export interface FullStepI {
  step: StepI;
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
  answers: Record<string, string>;
}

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
    const lastTimestamp = Math.max(...timestamps);
    const completedAt = new Date(lastTimestamp).toISOString();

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

    const answerMap: Record<string, string> = {};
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
  field_select_config?: FieldSelectConfigI;
}

export interface StepAnswerableI {
  step: StepI;
  fields: FieldAnswerableI[];
}

export interface FormAnswerableI {
  form: FormI;
  steps: StepAnswerableI[];
}

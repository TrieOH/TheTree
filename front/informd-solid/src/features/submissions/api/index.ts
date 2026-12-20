import { getAnswerableForm, getFullForm, submitResponse } from "@trieoh/informd-api";
import { orvalData } from "@trieoh/api-client";
import type { FormAnswerableI, FullFormI, SubmitRequestI } from "../model";

/*
 * The answerable view and the submission are public routes: they go through
 * the public transport (`{ public: true }`), so anonymous respondents can fill
 * a form. The full form (with every answer) needs a member's session.
 */

export const submissionKeys = {
  full: (formId: string) => ["forms", formId, "full"] as const,
  answerable: (formId: string) => ["forms", formId, "answerable"] as const,
};

/** Submits a response to an open form (public). Resolves once it is recorded. */
export const submitFormFn = (formId: string, submitData: SubmitRequestI) =>
  submitResponse(formId, submitData, { public: true }).then(orvalData<void>);

/** The form with its steps, fields and every submitted answer (members only). */
export const getFullFormResponseDetailsFn = (formId: string) =>
  getFullForm(formId).then(orvalData<FullFormI>);

export const allFormsResponsesQueryOptions = (formId: string) => ({
  queryKey: submissionKeys.full(formId),
  queryFn: () => getFullFormResponseDetailsFn(formId),
});

// Answer

/** The form with its steps and fields, for respondents (public). */
export const getFormAnswerableFn = (formId: string) =>
  getAnswerableForm(formId, { public: true }).then(orvalData<FormAnswerableI>);

export const allFormsAnswerableQueryOptions = (formId: string) => ({
  queryKey: submissionKeys.answerable(formId),
  queryFn: () => getFormAnswerableFn(formId),
});

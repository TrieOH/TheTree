import { bulkEditSteps, createStep, listSteps } from "@trieoh/informd-api";
import { orvalData, orvalItems } from "@trieoh/api-client";
import type { StepCreateI, StepI, StepUpdateI } from "../model";

/*
 * Same conventions as `@/features/forms/api`: query options are plain
 * `{ queryKey, queryFn }` objects, mutation functions resolve to the payload
 * and reject with the API's error.
 */

export const stepKeys = {
  all: (formId: string) => ["forms", formId, "steps"] as const,
};

/** Creates a step in a form. */
export const createStepFn = (formData: StepCreateI, formId: string) =>
  createStep(formId, formData).then(orvalData<StepI>);

/** Updates several steps of a form at once (title, description, position). */
export const bulkEditStepsFn = (formData: StepUpdateI[], formId: string) =>
  bulkEditSteps(formId, formData).then(() => undefined);

/** All steps of a form. */
export const getAllFormStepsFn = (formId: string) =>
  listSteps(formId).then(orvalItems<StepI>);

export const allFormsStepsQueryOptions = (formId: string) => ({
  queryKey: stepKeys.all(formId),
  queryFn: () => getAllFormStepsFn(formId),
});

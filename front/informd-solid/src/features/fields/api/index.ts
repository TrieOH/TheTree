import {
  bulkEditFields,
  createField,
  deleteField,
  editSelectConfig,
  getSelectConfig,
  listFields,
} from "@trieoh/informd-api";
import type {
  BulkEditFieldsRequest,
  CreateFieldRequest,
  EditSelectConfigRequest,
} from "@trieoh/informd-api/schemas";
import { orvalData, orvalItems } from "@trieoh/api-client";
import type {
  CreateFieldRequestI,
  CreateFieldSelectConfigRequestI,
  FieldI,
  FieldSelectConfigI,
  FieldUpdateI,
} from "../model";

/*
 * Same conventions as `@/features/forms/api`: query options are plain
 * `{ queryKey, queryFn }` objects, mutation functions resolve to the payload
 * and reject with the API's error. The app's field types keep the JSON-ish
 * members (`placeholder`, `default_value`, `options`, ...) loose, hence the
 * casts to the generated request types.
 */

export const fieldKeys = {
  byStep: (formId: string, stepId: string) =>
    ["forms", formId, "steps", stepId, "fields"] as const,
  selectConfig: (fieldId: string, formId: string, stepId: string) =>
    ["forms", formId, "steps", stepId, "fields", fieldId, "select_config"] as const,
};

/** Creates a field in a step. */
export const createFieldFn = (formData: CreateFieldRequestI, formId: string, stepId: string) =>
  createField(formId, stepId, formData as CreateFieldRequest).then(orvalData<FieldI>);

/** Updates several fields of a step at once. */
export const bulkEditFieldsFn = (formData: FieldUpdateI[], formId: string, stepId: string) =>
  bulkEditFields(formId, stepId, formData as BulkEditFieldsRequest).then(() => undefined);

/** Deletes a field. */
export const deleteFieldFn = (fieldId: string, formId: string, stepId: string) =>
  deleteField(formId, stepId, fieldId).then(() => undefined);

/** All fields of a step. */
export const getAllStepFieldsFn = (formId: string, stepId: string) =>
  listFields(formId, stepId).then(orvalItems<FieldI>);

export const allStepsFieldsQueryOptions = (formId: string, stepId: string) => ({
  queryKey: fieldKeys.byStep(formId, stepId),
  queryFn: () => getAllStepFieldsFn(formId, stepId),
});

// Field Select Config

/** Replaces the select configuration of a field. */
export const editFieldSelectConfigFn = (
  formData: CreateFieldSelectConfigRequestI,
  fieldId: string,
  formId: string,
  stepId: string,
) =>
  editSelectConfig(formId, stepId, fieldId, formData as EditSelectConfigRequest).then(
    orvalData<FieldSelectConfigI>,
  );

/** The select configuration of a field. */
export const getFieldSelectConfigFn = (fieldId: string, formId: string, stepId: string) =>
  getSelectConfig(formId, stepId, fieldId).then(orvalData<FieldSelectConfigI>);

export const allSelectConfigsQueryOptions = (fieldId: string, formId: string, stepId: string) => ({
  queryKey: fieldKeys.selectConfig(fieldId, formId, stepId),
  queryFn: () => getFieldSelectConfigFn(fieldId, formId, stepId),
});

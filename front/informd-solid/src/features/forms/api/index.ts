import {
  archiveForm,
  closeForm,
  createForm,
  getFormResponseCount,
  listMyArchivedForms,
  listMyForms,
  openForm,
  publishForm,
} from "@trieoh/informd-api";
import type { FormResponseCount } from "@trieoh/informd-api/schemas";
import { orvalData, orvalItems } from "@trieoh/api-client";
import type { FormCreateI, FormI } from "../model";

/*
 * Query options are plain `{ queryKey, queryFn }` objects for `useQuery` and
 * `warmQuery`. Mutation functions resolve to the payload and reject with the
 * API's error (an ApiError; read it with `errorMessage` from
 * `@/shared/lib/query-client`), so callers no longer check `response.success`.
 */

export const formKeys = {
  all: ["forms"] as const,
  archived: () => ["forms", "archived"] as const,
  responseCount: (formId: string) =>
    ["forms", formId, "responses", "count"] as const,
};

/** Creates a personal form owned by the current user. */
export const createFormFn = (formData: FormCreateI) =>
  createForm(formData).then(orvalData<FormI>);

/** All personal forms of the current user (archived ones excluded). */
export const getAllUserFormsFn = () => listMyForms().then(orvalItems<FormI>);

/** All archived personal forms of the current user. */
export const getAllUserArchivedFormsFn = () =>
  listMyArchivedForms().then(orvalItems<FormI>);

export const allUserFormsQueryOptions = () => ({
  queryKey: formKeys.all,
  queryFn: getAllUserFormsFn,
});

export const allUserArchivedFormsQueryOptions = () => ({
  queryKey: formKeys.archived(),
  queryFn: getAllUserArchivedFormsFn,
});

// Manage Form Status

/** Opens a draft form for responses. */
export const openFormFn = (formId: string) =>
  openForm(formId).then(orvalData<FormI>);

/** Closes an open form. */
export const closeFormFn = (formId: string) =>
  closeForm(formId).then(orvalData<FormI>);

/** Archives a closed form. */
export const archiveFormFn = (formId: string) =>
  archiveForm(formId).then(orvalData<FormI>);

/** Back to draft (only while open and without responses). */
export const publishFormFn = (formId: string) =>
  publishForm(formId).then(orvalData<FormI>);

// Response Count

export const getFormResponseCountFn = (formId: string) =>
  getFormResponseCount(formId).then(orvalData<FormResponseCount>);

export const formResponseCountQueryOptions = (formId: string) => ({
  queryKey: formKeys.responseCount(formId),
  queryFn: () => getFormResponseCountFn(formId),
});

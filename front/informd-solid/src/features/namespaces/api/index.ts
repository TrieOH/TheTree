import {
  inviteToNamespace,
  createForm,
  createNamespace,
  listMyArchivedForms,
  listMyForms,
  listNamespaceMembers,
  listNamespaces,
  removeNamespaceMember,
} from "@trieoh/informd-api";
import { orvalData, orvalItems } from "@trieoh/api-client";
import type { FormCreateI, FormI } from "@/features/forms/model";
import type {
  MemberAddToNamespaceI,
  NamespaceCreateI,
  NamespaceI,
  NamespaceMemberI,
} from "../model";

/* Same conventions as features/forms/api: payloads resolve, errors reject. */

export const namespaceKeys = {
  all: ["namespaces"] as const,
  members: (namespaceId: string) =>
    ["namespaces", namespaceId, "members"] as const,
  forms: (namespaceId: string) => ["namespaces", namespaceId, "forms"] as const,
  archivedForms: (namespaceId: string) =>
    ["namespaces", namespaceId, "forms", "archived"] as const,
};

/** Creates a namespace owned by the current user. */
export const createNamespaceFn = (namespaceData: NamespaceCreateI) =>
  createNamespace(namespaceData).then(orvalData<NamespaceI>);

/** Namespaces the current user belongs to. */
export const getAllNamespacesFn = () =>
  listNamespaces().then(orvalItems<NamespaceI>);

export const allNamespacesQueryOptions = () => ({
  queryKey: namespaceKeys.all,
  queryFn: getAllNamespacesFn,
});

// Members

export const addMemberToNamespaceFn = (
  namespaceId: string,
  memberData: MemberAddToNamespaceI,
) => inviteToNamespace(namespaceId, memberData).then(orvalData<unknown>);

export const removeMemberFromNamespaceFn = (
  namespaceId: string,
  userId: string,
) => removeNamespaceMember(namespaceId, userId).then(orvalData<unknown>);

export const getAllNamespacesMemberFn = (namespaceId: string) =>
  listNamespaceMembers(namespaceId).then(orvalItems<NamespaceMemberI>);

export const allNamespacesMembersQueryOptions = (namespaceId: string) => ({
  queryKey: namespaceKeys.members(namespaceId),
  queryFn: () => getAllNamespacesMemberFn(namespaceId),
});

// Forms

/** Creates a form inside the namespace (the namespace's owner owns it). */
export const createFormOnNamespaceFn = (
  namespaceId: string,
  formData: FormCreateI,
) =>
  createForm({ ...formData, namespace_id: namespaceId }).then(orvalData<FormI>);

export const getAllNamespacesFormsFn = (namespaceId: string) =>
  listMyForms({ namespace_id: namespaceId }).then(orvalItems<FormI>);

export const getAllNamespacesArchivedFormsFn = (namespaceId: string) =>
  listMyArchivedForms({ namespace_id: namespaceId }).then(orvalItems<FormI>);

export const allNamespacesFormsQueryOptions = (namespaceId: string) => ({
  queryKey: namespaceKeys.forms(namespaceId),
  queryFn: () => getAllNamespacesFormsFn(namespaceId),
});

export const allNamespacesArchivedFormsQueryOptions = (
  namespaceId: string,
) => ({
  queryKey: namespaceKeys.archivedForms(namespaceId),
  queryFn: () => getAllNamespacesArchivedFormsFn(namespaceId),
});

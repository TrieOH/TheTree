import { addFormMember, listFormMembers, removeFormMember } from "@trieoh/informd-api";
import { orvalData, orvalItems } from "@trieoh/api-client";
import type { FormMemberI, MemberAddToFormI } from "../model/member";

/* Same conventions as ./index.ts: payloads resolve, errors reject. */

export const formMemberKeys = {
  all: (formId: string) => ["forms", formId, "members"] as const,
};

/** Adds a user to the form with the given role. */
export const addMemberToFormFn = (memberData: MemberAddToFormI, formId: string) =>
  addFormMember(formId, memberData).then(orvalData<unknown>);

/** Removes a user from the form. */
export const removeMemberFromFormFn = (userId: string, formId: string) =>
  removeFormMember(formId, { user_id: userId }).then(orvalData<unknown>);

/** All members of the form. */
export const getAllFormsMembersFn = (formId: string) =>
  listFormMembers(formId).then(orvalItems<FormMemberI>);

export const allFormsMembersQueryOptions = (formId: string) => ({
  queryKey: formMemberKeys.all(formId),
  queryFn: () => getAllFormsMembersFn(formId),
});

import type { AddFormMemberRequest, FormMember } from "@trieoh/informd-api/schemas";
import { FormMemberRole } from "@trieoh/informd-api/schemas";
import { Schema, createSchema, minLength } from "@trieoh/front-core-solid";

export type FormMemberStatusI = FormMemberRole;

export const memberAddToFormSchema = createSchema(
  Schema.Struct({
    user_id: Schema.String.pipe(minLength(1, { message: "User ID is required" })),
    role: Schema.Literals([
      FormMemberRole.member,
      FormMemberRole.admin,
      FormMemberRole.owner,
    ]).annotate({ message: "Invalid role" }),
  }),
);

export type MemberAddToFormI = AddFormMemberRequest;

export interface FormMemberI extends Omit<FormMember, "role"> {
  role: FormMemberStatusI;
}

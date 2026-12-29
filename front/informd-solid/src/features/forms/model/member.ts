import type { InviteRequest, Member } from "@trieoh/informd-api/schemas";
import { Role } from "@trieoh/informd-api/schemas";
import { Schema, createSchema } from "@trieoh/front-core-solid";

export type FormMemberStatusI = Role;

export const memberAddToFormSchema = createSchema(
  Schema.Struct({
    email: Schema.String.check(Schema.isPattern(/^[^\s@]+@[^\s@]+\.[^\s@]+$/)),
    role: Schema.Literals([Role.member, Role.admin]).annotate({
      message: "Invalid role",
    }),
  }),
);

export type MemberAddToFormI = InviteRequest;

export interface FormMemberI extends Omit<Member, "role"> {
  role: FormMemberStatusI;
}

import type {
  InviteRequest,
  CreateNamespaceRequest,
  Namespace,
  Member,
} from "@trieoh/informd-api/schemas";
import { Role } from "@trieoh/informd-api/schemas";
import { Schema, createSchema, minLength } from "@trieoh/front-core-solid";

export const namespaceCreateSchema = createSchema(
  Schema.Struct({
    name: Schema.String.pipe(
      minLength(3, { message: "Name must be at least 3 characters long" }),
    ),
  }),
);

export type NamespaceCreateI = CreateNamespaceRequest;

export type NamespaceI = Namespace;

// Member

export type RoleI = Role;

export const memberAddToNamespaceSchema = createSchema(
  Schema.Struct({
    email: Schema.String.check(Schema.isPattern(/^[^\s@]+@[^\s@]+\.[^\s@]+$/)),
    role: Schema.Literals([Role.member, Role.admin]).annotate({
      message: "Invalid role",
    }),
  }),
);

export type MemberAddToNamespaceI = InviteRequest;

export interface NamespaceMemberI extends Omit<Member, "role"> {
  role: RoleI;
}

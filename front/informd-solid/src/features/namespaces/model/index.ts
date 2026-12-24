import type {
  AddNamespaceMemberRequest,
  CreateNamespaceRequest,
  Namespace,
  NamespaceMember,
} from "@trieoh/informd-api/schemas";
import { NamespaceMemberRole } from "@trieoh/informd-api/schemas";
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

export type NamespaceMemberRoleI = NamespaceMemberRole;

export const memberAddToNamespaceSchema = createSchema(
  Schema.Struct({
    user_id: Schema.String.pipe(minLength(1, { message: "User ID is required" })),
    role: Schema.Literals([
      NamespaceMemberRole.member,
      NamespaceMemberRole.admin,
      NamespaceMemberRole.owner,
    ]).annotate({ message: "Invalid role" }),
  }),
);

export type MemberAddToNamespaceI = AddNamespaceMemberRequest;

export interface NamespaceMemberI extends Omit<NamespaceMember, "role"> {
  role: NamespaceMemberRoleI;
}

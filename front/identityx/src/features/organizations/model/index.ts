import type {
  CreateOrganizationRequest,
  Organization,
  OrganizationMember,
} from "@trieoh/identityx-api/schemas";
import z from "zod";

export const organizationCreateSchema = z.object({
  name: z
    .string({ error: "Name is required" })
    .min(3, "Name must be at least 3 characters long"),
  slug: z
    .string({ error: "Slug is required" })
    .min(3, "Slug must be at least 3 characters long"),
}) satisfies z.ZodType<CreateOrganizationRequest>;

export type OrganizationCreateI = CreateOrganizationRequest;

export type OrganizationI = Organization;

// Member

export type OrganizationMemberRoleI = "member" | "admin" | "owner";

export interface OrganizationMemberI extends Omit<OrganizationMember, "role"> {
  role: OrganizationMemberRoleI;
}

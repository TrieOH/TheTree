import { createSchema, Schema } from "@trieoh/front-core-solid/effect-schema";
import type {
  Invitation,
  OrganizationMember,
  OrganizationRole,
} from "@trieoh/payssage-api/schemas";
import { auditSearch } from "@/features/audit/model/search";
import { httpStatus, problemId } from "@/shared/lib/api-response";
import { choice } from "@/shared/lib/search-choice";
import type { Account } from "./people";

export const slugHelp =
  "Use de 2 a 39 caracteres com letras minúsculas, números, hífen ou sublinhado.";
export const organizationsSearch = createSchema(
  Schema.Struct({
    /** Only the ones that can still come back. */
    status: choice(["deleted"]),
  }),
);
export const organizationSearch = createSchema(
  Schema.Struct({
    ...auditSearch,
    /** The team is shown without one. */
    tab: choice(["audit", "settings"]),
  }),
);
export type OrganizationTab = "team" | "audit" | "settings";

export const roles: Record<OrganizationRole, string> = {
  owner: "Proprietário",
  admin: "Administrador",
  finance: "Financeiro",
  member: "Membro",
};
/** What each role may do, besides what the ones before it do. */
export const roleHints: Record<InvitationRole, string> = {
  member: "Vê os pagamentos e o que há nas carteiras.",
  finance: "Vê tudo, devolve pagamentos e lê os relatórios.",
  admin: "Muda tudo: chaves, vendedores, configurações e a equipe.",
};
export const invitationRoles = ["member", "finance", "admin"] as const;
export type InvitationRole = (typeof invitationRoles)[number];
/** The one that is chosen, or the one that may do the least. */
export const invitationRole = (value: unknown): InvitationRole =>
  invitationRoles.find((role) => role === value) ?? "member";

/** Whether the person may change or remove a member. An admin is up to the owner. */
export function canChangeMember(
  member: { member_id: string; role: OrganizationRole },
  me: { id?: string; owner: boolean; admin: boolean },
) {
  if (member.role === "owner" || member.member_id === me.id) return false;
  return me.owner || (me.admin && member.role !== "admin");
}

/** Someone of the team, or an invitation that nobody answered yet. */
export type TeamRow = {
  id: string;
  /** What to sort by: when they came in, or were invited. */
  since: string;
  role: OrganizationRole;
  name?: string;
  email?: string;
  photo?: string;
} & (
  | { member: OrganizationMember; invitation?: undefined }
  | { invitation: Invitation; member?: undefined }
);
export const teamRows = (
  members: readonly OrganizationMember[],
  invitations: readonly Invitation[],
  accounts: readonly Account[],
): TeamRow[] => [
  ...members.map((member) => ({
    ...accounts.find(({ id }) => id === member.member_id),
    id: member.member_id,
    since: member.joined_at,
    role: member.role,
    member,
  })),
  ...invitations.map((invitation) => ({
    id: invitation.id,
    since: invitation.created_at,
    role: invitation.role,
    email: invitation.email,
    invitation,
  })),
];

/** What to say when looking for someone of the team by e-mail fails. */
export const findProblem = (error: unknown) =>
  httpStatus(error) === 404 || problemId(error) === "not-org-member"
    ? "Ninguém desta equipe usa esse e-mail."
    : "Não foi possível buscar. Tente de novo.";

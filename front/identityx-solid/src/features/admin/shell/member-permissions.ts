import type {
  InvitationRole,
  OrganizationMember,
  ProjectMember,
  ProjectRole,
} from "@trieoh/identityx-api/schemas";

export type MemberItem = ProjectMember | OrganizationMember;

type Member = {
  actor_id: string;
  role: ProjectRole;
  inherited?: boolean;
};

export function canManageMember(
  actor: Member | undefined,
  target: Member,
  primaryOwnerId: string | undefined,
): boolean {
  if (!actor || target.inherited || actor.actor_id === target.actor_id) return false;
  if (target.actor_id === primaryOwnerId) return false;
  if (target.role === "owner" && !primaryOwnerId) return false;
  return actor.role === "owner" ||
    (actor.role === "admin" && target.role === "member");
}

export function canInviteMember(
  actorRole: ProjectRole | undefined,
  invitedRole: InvitationRole,
): boolean {
  return actorRole === "owner" ||
    (actorRole === "admin" && invitedRole !== "owner");
}

export function transferableOrganizationId(
  scope: { organizationId?: string; ownerId?: string },
  actorId: string | undefined,
  targetId: string,
) {
  if (!actorId || !targetId || actorId === targetId) return undefined;
  if (scope.ownerId !== actorId) return undefined;
  return scope.organizationId;
}

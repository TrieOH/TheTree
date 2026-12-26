import type { ProjectRole } from "@trieoh/identityx-api/schemas";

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

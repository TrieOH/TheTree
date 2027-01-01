import type { Invitation } from "@trieoh/identityx-api/schemas";
import { appQueryClient } from "@/shared/lib/query-client";
import { organizationKeys } from "@/features/organizations/api/query-keys";
import { projectKeys } from "@/features/projects/api/query-keys";
import { profileKeys } from "@/features/profiles/api/query-keys";
import { invitationKeys } from "./query-keys";

export async function syncPendingInvitation(invitation: Invitation) {
  const queryKey = invitationKeys.scope(
    invitation.organization_id ?? undefined,
    invitation.project_id ?? undefined,
  );
  if (!appQueryClient.getQueryData(queryKey)) {
    await appQueryClient.invalidateQueries({ queryKey, exact: true });
    return;
  }
  await appQueryClient.cancelQueries({ queryKey, exact: true });
  appQueryClient.setQueryData<Invitation[]>(queryKey, (items) => {
    const others = items?.filter((item) => item.id !== invitation.id);
    return others && [invitation, ...others];
  });
}

export async function refreshMembership(invitation: Invitation) {
  const { project_id, organization_id } = invitation;
  const keys: (readonly unknown[])[] = project_id
    ? [projectKeys.lists(), projectKeys.members(project_id)]
    : [organizationKeys.lists()];
  if (organization_id) {
    keys.push(organizationKeys.members(organization_id));
    if (project_id) keys.push(organizationKeys.projects(organization_id));
  }
  await Promise.all(
    [...keys, profileKeys.accessibleProjectIds()].map((queryKey) =>
      appQueryClient.invalidateQueries({ queryKey, exact: true }),
    ),
  );
}

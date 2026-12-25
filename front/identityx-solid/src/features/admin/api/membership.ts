import { assertDataResponse } from "@/shared/lib/api-response";
import {
  transferOrganizationOwnership,
  updateOrganizationMemberRole,
  updateProjectMemberRole,
} from "@trieoh/identityx-api";
import type {
  OrganizationMember,
  ProjectMember,
} from "@trieoh/identityx-api/schemas";
import { organizationKeys } from "@/features/organizations/api/query-keys";
import { projectKeys } from "@/features/projects/api/query-keys";
import { appQueryClient } from "@/shared/lib/query-client";

type Member = OrganizationMember | ProjectMember;

export async function changeMemberRole(
  {
    projectId,
    organizationId,
  }: { projectId?: string; organizationId?: string },
  actorId: string,
  role: Member["role"],
) {
  if (!projectId && !organizationId) throw new Error("Missing workspace.");
  const result = projectId
    ? await updateProjectMemberRole(projectId, actorId, { role })
    : await updateOrganizationMemberRole(organizationId!, actorId, { role });
  assertDataResponse(result);
  const queryKey = projectId
    ? projectKeys.members(projectId)
    : organizationKeys.members(organizationId!);
  await appQueryClient.cancelQueries({ queryKey, exact: true });
  appQueryClient.setQueryData<Member[]>(queryKey, (items) =>
    items?.map((item) =>
      item.actor_id === actorId ? { ...item, role: result.data.role } : item,
    ),
  );
}

export async function transferWorkspace(
  organizationId: string,
  actorId: string,
) {
  const result = await transferOrganizationOwnership(organizationId, {
    new_owner_id: actorId,
  });
  assertDataResponse(result);
  appQueryClient.setQueryData(
    organizationKeys.detail(organizationId),
    result.data,
  );
  const keys = [
    organizationKeys.members(organizationId),
    organizationKeys.lists(),
    organizationKeys.projects(organizationId),
  ];
  await Promise.all(
    keys.map((queryKey) =>
      appQueryClient.invalidateQueries({ queryKey, exact: true }),
    ),
  );
  return result.data;
}

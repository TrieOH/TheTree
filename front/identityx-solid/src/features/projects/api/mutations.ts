import { assertDataResponse } from "@/shared/lib/api-response";
import { profileKeys } from "@/features/profiles/api/query-keys";
import { organizationKeys } from "@/features/organizations/api/query-keys";
import {
  banProjectUser,
  cancelProjectTransfer,
  createActor,
  createProject,
  removeDataProtectionContact,
  setDataProtectionContact,
  setProjectLegalIdentity,
  transferProject,
  unbanProjectUser,
} from "@trieoh/identityx-api";
import type { Actor, Ban, Project } from "@trieoh/identityx-api/schemas";
import { appQueryClient } from "@/shared/lib/query-client";
import { syncProjectCaches } from "./cache";
import { projectKeys } from "./query-keys";

export async function createDirectoryProject(
  input: Parameters<typeof createProject>[0],
) {
  const result = await createProject(input);
  assertDataResponse(result);
  const { data } = result;
  const queryKey = input.organization_id
    ? organizationKeys.projects(input.organization_id)
    : projectKeys.lists();
  await appQueryClient.cancelQueries({ queryKey, exact: true });
  syncProjectCaches(appQueryClient, data, input.organization_id ?? undefined);
}

export async function createProjectActor(
  projectId: string,
  input: Parameters<typeof createActor>[1],
) {
  const result = await createActor(projectId, input);
  assertDataResponse(result);
  const { data } = result;
  const queryKey = projectKeys.actors(projectId);
  await appQueryClient.cancelQueries({ queryKey, exact: true });

  const actors = appQueryClient.setQueryData<Actor[]>(queryKey, (previous) =>
    previous?.some((actor) => actor.id === data.id)
      ? previous
      : previous?.concat(data),
  );
  if (!actors) void appQueryClient.invalidateQueries({ queryKey, exact: true });
}

export async function transferProjectOwnership(
  project: Project,
  input: Parameters<typeof transferProject>[1],
) {
  const result = await transferProject(project.id, input);
  assertDataResponse(result);
  const updated = result.data;
  const transferKey = projectKeys.transfer(project.id);
  await appQueryClient.cancelQueries({ queryKey: transferKey, exact: true });
  appQueryClient.setQueryData(transferKey, updated.pending_transfer);
  if (updated.pending_transfer) return updated;

  const detail = projectKeys.detail(project.id);
  const affected = [
    detail,
    projectKeys.lists(),
    projectKeys.members(project.id),
    profileKeys.accessibleProjectIds(),
  ];
  await Promise.all(
    affected.map((queryKey) =>
      appQueryClient.cancelQueries({ queryKey, exact: true }),
    ),
  );
  appQueryClient.setQueryData(detail, updated);
  const organizations = new Set([
    project.organization_id,
    updated.organization_id,
  ]);
  for (const id of organizations) {
    if (!id) continue;
    const queryKey = organizationKeys.projects(id);
    if (!appQueryClient.getQueryData(queryKey)) continue;
    await appQueryClient.cancelQueries({ queryKey, exact: true });
    appQueryClient.setQueryData<Project[]>(queryKey, (items) => {
      const others = items?.filter((item) => item.id !== project.id);
      return others && id === updated.organization_id
        ? [...others, updated]
        : others;
    });
  }
  await Promise.all(
    affected.map((queryKey) =>
      appQueryClient.invalidateQueries({
        queryKey,
        exact: true,
        refetchType: "none",
      }),
    ),
  );
  return updated;
}

export async function cancelPendingProjectTransfer(projectId: string) {
  await cancelProjectTransfer(projectId);
  appQueryClient.setQueryData(projectKeys.transfer(projectId), null);
}

export async function saveProjectLegalIdentity(
  projectId: string,
  input: Parameters<typeof setProjectLegalIdentity>[1],
) {
  const res = await setProjectLegalIdentity(projectId, input);
  assertDataResponse(res);
  appQueryClient.setQueryData(projectKeys.legalIdentity(projectId), res.data);
  void appQueryClient.invalidateQueries({
    queryKey: projectKeys.verification(projectId),
  });
  return res.data;
}

export async function saveProjectDataProtectionContact(
  projectId: string,
  input: Parameters<typeof setDataProtectionContact>[1],
) {
  const res = await setDataProtectionContact(projectId, input);
  assertDataResponse(res);
  syncProjectCaches(appQueryClient, res.data);
  void appQueryClient.invalidateQueries({
    queryKey: projectKeys.verification(projectId),
  });
  return res.data;
}

export async function deleteProjectDataProtectionContact(projectId: string) {
  await removeDataProtectionContact(projectId);
  appQueryClient.setQueryData<Project>(
    projectKeys.detail(projectId),
    (previous) =>
      previous ? { ...previous, data_protection_contact: null } : previous,
  );
  void appQueryClient.invalidateQueries({
    queryKey: projectKeys.verification(projectId),
  });
}

export async function banProjectActor(
  projectId: string,
  actorId: string,
  reason: string,
) {
  await banProjectUser(projectId, actorId, { reason });
  await appQueryClient.invalidateQueries({
    queryKey: projectKeys.bans(projectId),
  });
}

export async function unbanProjectActor(projectId: string, actorId: string) {
  await unbanProjectUser(projectId, actorId);
  appQueryClient.setQueryData<Ban[]>(projectKeys.bans(projectId), (previous) =>
    previous?.filter((ban) => ban.actor_id !== actorId),
  );
}

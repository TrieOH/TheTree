import { assertDataResponse } from "@/shared/lib/api-response";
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
import {
  refreshVerification,
  syncPendingTransfer,
  syncProjectCaches,
  syncTransferredProject,
} from "./cache";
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
  await syncTransferredProject(appQueryClient, project, updated);
  return updated;
}

export async function cancelPendingProjectTransfer(projectId: string) {
  await cancelProjectTransfer(projectId);
  await syncPendingTransfer(appQueryClient, projectId, null);
}

export async function saveProjectLegalIdentity(
  projectId: string,
  input: Parameters<typeof setProjectLegalIdentity>[1],
) {
  const res = await setProjectLegalIdentity(projectId, input);
  assertDataResponse(res);
  appQueryClient.setQueryData(projectKeys.legalIdentity(projectId), res.data);
  void refreshVerification(appQueryClient, projectId);
  return res.data;
}

export async function saveProjectDataProtectionContact(
  projectId: string,
  input: Parameters<typeof setDataProtectionContact>[1],
) {
  const res = await setDataProtectionContact(projectId, input);
  assertDataResponse(res);
  syncProjectCaches(appQueryClient, res.data);
  return res.data;
}

export async function deleteProjectDataProtectionContact(projectId: string) {
  await removeDataProtectionContact(projectId);
  const project = appQueryClient.getQueryData<Project>(projectKeys.detail(projectId));
  if (project) {
    syncProjectCaches(appQueryClient, { ...project, data_protection_contact: null });
  } else {
    await refreshVerification(appQueryClient, projectId);
  }
}

export async function banProjectActor(
  projectId: string,
  actorId: string,
  reason: string,
) {
  const result = await banProjectUser(projectId, actorId, { reason });
  assertDataResponse(result);
  await syncBan(projectId, actorId, result.data);
}

export async function unbanProjectActor(projectId: string, actorId: string) {
  await unbanProjectUser(projectId, actorId);
  await syncBan(projectId, actorId);
}

async function syncBan(projectId: string, actorId: string, ban?: Ban) {
  const queryKey = projectKeys.bans(projectId);
  if (!appQueryClient.getQueryData(queryKey)) {
    return appQueryClient.invalidateQueries({ queryKey, exact: true });
  }
  await appQueryClient.cancelQueries({ queryKey, exact: true });
  appQueryClient.setQueryData<Ban[]>(queryKey, (previous) => {
    const remaining = previous?.filter((item) => item.actor_id !== actorId);
    if (!remaining || !ban) return remaining;
    const index = remaining.findIndex((item) => item.id < ban.id);
    remaining.splice(index < 0 ? remaining.length : index, 0, ban);
    return remaining;
  });
}

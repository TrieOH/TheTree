import { assertDataResponse } from "@/shared/lib/api-response";
import { profileKeys } from "@/features/profiles/api/query-keys";
import { organizationKeys } from "@/features/organizations/api/query-keys";
import {
  createActor,
  createProject,
  transferProject,
} from "@trieoh/identityx-api";
import type { Actor, Project } from "@trieoh/identityx-api/schemas";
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

  if (data && "id" in data) {
    const actors = appQueryClient.setQueryData<Actor[]>(queryKey, (actors) => {
      if (!actors || actors.some((actor) => actor.id === data.id))
        return actors;
      return [...actors, data];
    });
    if (actors) return;
  }
  void appQueryClient.invalidateQueries({ queryKey, exact: true });
}

export async function transferProjectOwnership(
  project: Project,
  input: Parameters<typeof transferProject>[1],
) {
  const result = await transferProject(project.id, input);
  assertDataResponse(result);
  const updated = result.data;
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

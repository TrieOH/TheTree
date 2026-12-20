import {
  getProject,
  listActors,
  listProjectMembers,
  listProjects,
} from "@trieoh/identityx-api";
import type {
  Actor,
  Project,
  ProjectMember,
} from "@trieoh/identityx-api/schemas";
import { appQueryClient } from "@/shared/lib/query-client";
import { projectKeys } from "./query-keys";

import { organizationProjectsQueryOptions } from "@/features/organizations/api";
export { projectKeys };

export function scopedProjectsQueryOptions(org?: string) {
  return org ? organizationProjectsQueryOptions(org) : projectsQueryOptions();
}

export function projectQueryOptions(projectId: string, org?: string) {
  const listKey = scopedProjectsQueryOptions(org).queryKey;
  return {
    queryKey: projectKeys.detail(projectId),
    queryFn: async ({ signal }: { signal: AbortSignal }): Promise<Project> => {
      const result = await getProject(projectId, { signal });
      if (result.status !== 200) throw result;
      return result.data;
    },
    initialData: () =>
      appQueryClient
        .getQueryData<Project[]>(listKey)
        ?.find((item) => item.id === projectId),
    initialDataUpdatedAt: () =>
      appQueryClient.getQueryState(listKey)?.dataUpdatedAt,
  };
}

export function projectsQueryOptions() {
  return {
    queryKey: projectKeys.lists(),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<Project[]> => {
      const result = await listProjects(undefined, { signal });
      if (result.status !== 200) throw new Error("Could not load projects.");
      return result.data.items;
    },
  };
}

export function projectActorsQueryOptions(projectId: string) {
  return {
    queryKey: projectKeys.actors(projectId),
    queryFn: async ({ signal }: { signal: AbortSignal }): Promise<Actor[]> => {
      const result = await listActors(projectId, { signal });
      if (result.status !== 200) throw new Error("Could not load actors.");
      return result.data.items;
    },
  };
}

export function projectMembersQueryOptions(projectId: string) {
  return {
    queryKey: projectKeys.members(projectId),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<ProjectMember[]> => {
      const result = await listProjectMembers(projectId, { signal });
      if (result.status !== 200) throw new Error("Could not load members.");
      return result.data.items;
    },
  };
}

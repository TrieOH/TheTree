import {
  listActors,
  listOrganizationProjectMembers,
  listProjectMembers,
  listProjects,
} from "@trieoh/identityx-api";
import type {
  Actor,
  Project,
  ProjectMember,
} from "@trieoh/identityx-api/schemas";
import { loadResources, type Resource } from "../ui/Resources";
import { projectKeys } from "./query-keys";

import { organizationProjectsQueryOptions } from "@/features/organizations/api";
export { projectKeys };

export function scopedProjectsQueryOptions(org?: string) {
  return org ? organizationProjectsQueryOptions(org) : projectsQueryOptions();
}

export function projectsQueryOptions() {
  return {
    queryKey: projectKeys.lists(),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<Project[]> => {
      const result = await listProjects({ signal });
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

export function projectMembersQueryOptions(
  projectId: string,
  organizationId?: string,
) {
  return {
    queryKey: projectKeys.members(projectId),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<ProjectMember[]> => {
      const result = organizationId
        ? await listOrganizationProjectMembers(organizationId, projectId, {
            signal,
          })
        : await listProjectMembers(projectId, { signal });
      if (result.status !== 200) throw new Error("Could not load members.");
      return result.data.items;
    },
  };
}

export function projectResourcesQueryOptions(
  projectId: string,
  section: string,
) {
  return {
    queryKey: projectKeys.resources(projectId, section),
    queryFn: ({ signal }: { signal: AbortSignal }): Promise<Resource[]> =>
      loadResources(projectId, section, signal),
  };
}

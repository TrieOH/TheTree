import { assertDataResponse } from "@/shared/lib/api-response";
import {
  getProject,
  getProjectLegalIdentity,
  getProjectTransfer,
  getProjectVerification,
  listActors,
  listProjectMembers,
  listProjects,
  listProjectUserBans,
} from "@trieoh/identityx-api";
import { httpStatus } from "@/features/admin/shell/errors";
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
      assertDataResponse(result);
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
      assertDataResponse(result);
      return result.data.items;
    },
  };
}

export function projectTransferQueryOptions(projectId: string) {
  return {
    queryKey: projectKeys.transfer(projectId),
    queryFn: async ({ signal }: { signal: AbortSignal }) => {
      try {
        const res = await getProjectTransfer(projectId, { signal });
        return res.status === 200 ? res.data : null;
      } catch (err) {
        if (httpStatus(err) === 404) return null;
        throw err;
      }
    },
  };
}

export function projectVerificationQueryOptions(projectId: string) {
  return {
    queryKey: projectKeys.verification(projectId),
    queryFn: async ({ signal }: { signal: AbortSignal }) => {
      const res = await getProjectVerification(projectId, { signal });
      return res.status === 200 ? res.data : null;
    },
  };
}

export function projectLegalIdentityQueryOptions(
  projectId: string,
  enabled: boolean,
) {
  return {
    queryKey: projectKeys.legalIdentity(projectId),
    enabled,
    queryFn: async ({ signal }: { signal: AbortSignal }) => {
      try {
        const res = await getProjectLegalIdentity(projectId, { signal });
        return res.status === 200 ? res.data : null;
      } catch (err) {
        if (httpStatus(err) === 404 || httpStatus(err) === 403) return null;
        throw err;
      }
    },
  };
}

export function projectBansQueryOptions(projectId: string) {
  return {
    queryKey: projectKeys.bans(projectId),
    queryFn: async ({ signal }: { signal: AbortSignal }) => {
      const res = await listProjectUserBans(projectId, undefined, { signal });
      return res.status === 200 ? res.data.items : [];
    },
  };
}

export function projectActorsQueryOptions(projectId: string) {
  return {
    queryKey: projectKeys.actors(projectId),
    queryFn: async ({ signal }: { signal: AbortSignal }): Promise<Actor[]> => {
      const result = await listActors(projectId, { signal });
      assertDataResponse(result);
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
      assertDataResponse(result);
      return result.data.items;
    },
  };
}

import {
  getProjectLegalIdentityQuery,
  getProjectQuery,
  getProjectTransferQuery,
  getProjectVerificationQuery,
  listActorsQuery,
  listProjectMembersQuery,
  listProjectsQuery,
  listProjectUserBansQuery,
} from "@gen/queries";
import { httpStatus } from "@/features/admin/shell/errors";
import type { Project } from "@trieoh/identityx-api/schemas";
import { appQueryClient } from "@/shared/lib/query-client";
import { organizationProjectsQueryOptions } from "@/features/organizations/api";
import { projectKeys } from "./query-keys";

export { projectKeys };

export function scopedProjectsQueryOptions(org?: string) {
  return org ? organizationProjectsQueryOptions(org) : projectsQueryOptions();
}

export function projectQueryOptions(projectId: string, org?: string) {
  const listKey = scopedProjectsQueryOptions(org).queryKey;
  return {
    ...getProjectQuery(projectId),
    initialData: () =>
      appQueryClient
        .getQueryData<Project[]>(listKey)
        ?.find((item) => item.id === projectId),
    initialDataUpdatedAt: () =>
      appQueryClient.getQueryState(listKey)?.dataUpdatedAt,
  };
}

export function projectsQueryOptions() {
  return listProjectsQuery();
}

export function projectTransferQueryOptions(projectId: string) {
  const query = getProjectTransferQuery(projectId);
  return {
    queryKey: query.queryKey,
    queryFn: async ({ signal }: { signal: AbortSignal }) => {
      try {
        return await query.queryFn({ signal });
      } catch (err) {
        if (httpStatus(err) === 404) return null;
        throw err;
      }
    },
  };
}

export function projectVerificationQueryOptions(projectId: string) {
  return getProjectVerificationQuery(projectId);
}

export function projectLegalIdentityQueryOptions(
  projectId: string,
  enabled: boolean,
) {
  const query = getProjectLegalIdentityQuery(projectId);
  return {
    queryKey: query.queryKey,
    enabled,
    queryFn: async ({ signal }: { signal: AbortSignal }) => {
      try {
        return await query.queryFn({ signal });
      } catch (err) {
        if (httpStatus(err) === 404 || httpStatus(err) === 403) return null;
        throw err;
      }
    },
  };
}

export function projectBansQueryOptions(projectId: string) {
  return listProjectUserBansQuery(projectId);
}

export function projectActorsQueryOptions(projectId: string) {
  return listActorsQuery(projectId);
}

export function projectMembersQueryOptions(projectId: string) {
  return listProjectMembersQuery(projectId);
}

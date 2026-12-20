import {
  getOrganization,
  listMyOrganizations,
  listOrganizationMembers,
  listProjects,
} from "@trieoh/identityx-api";
import type {
  MyOrganization,
  Organization,
  OrganizationMember,
  Project,
} from "@trieoh/identityx-api/schemas";
import { projectKeys } from "@/features/projects/api/query-keys";
import { appQueryClient } from "@/shared/lib/query-client";
import { organizationKeys } from "./query-keys";

export { organizationKeys };

export function organizationsQueryOptions() {
  return {
    queryKey: organizationKeys.lists(),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<MyOrganization[]> => {
      const result = await listMyOrganizations({ signal });
      if (result.status !== 200)
        throw new Error("Could not load organizations.");
      return result.data.items;
    },
  };
}

export function organizationQueryOptions(organizationId: string) {
  return {
    queryKey: organizationKeys.detail(organizationId),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<Organization> => {
      const res = await getOrganization(organizationId, { signal });
      if (res.status !== 200) throw res;
      return res.data;
    },
    placeholderData: () =>
      appQueryClient
        .getQueryData<Organization[]>(organizationKeys.lists())
        ?.find((item) => item.id === organizationId),
  };
}

export function organizationProjectsQueryOptions(organizationId: string) {
  return {
    queryKey: organizationKeys.projects(organizationId),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<Project[]> => {
      const result = await listProjects(
        { organization_id: organizationId },
        { signal },
      );
      if (result.status !== 200)
        throw new Error("Could not load organization projects.");
      return result.data.items;
    },
    initialData: () => {
      const all = appQueryClient.getQueryData<Project[]>(projectKeys.lists());
      return all?.filter((p) => p.organization_id === organizationId);
    },
    initialDataUpdatedAt: () =>
      appQueryClient.getQueryState(projectKeys.lists())?.dataUpdatedAt,
  };
}

export function organizationMembersQueryOptions(organizationId: string) {
  return {
    queryKey: organizationKeys.members(organizationId),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<OrganizationMember[]> => {
      const result = await listOrganizationMembers(organizationId, { signal });
      if (result.status !== 200)
        throw new Error("Could not load organization members.");
      return result.data.items;
    },
  };
}

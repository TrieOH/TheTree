import {
  listOrganizationMembers,
  listMyOrganizations,
  listProjects,
} from "@trieoh/identityx-api";
import type {
  MyOrganization,
  OrganizationMember,
  Project,
} from "@trieoh/identityx-api/schemas";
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

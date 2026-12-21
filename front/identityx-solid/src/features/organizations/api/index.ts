import { assertDataResponse } from "@/shared/lib/api-response";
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
      assertDataResponse(result);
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
      assertDataResponse(res);
      return res.data;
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
      assertDataResponse(result);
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
      assertDataResponse(result);
      return result.data.items;
    },
  };
}

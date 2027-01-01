import {
  getOrganizationQuery,
  listMyOrganizationsQuery,
  listOrganizationMembersQuery,
  listProjectsQuery,
} from "@gen/queries";

export const organizationKeys = {
  all: ["identityx", "organizations"] as const,
  lists: () => listMyOrganizationsQuery().queryKey,
  details: () => getOrganizationQuery.queryKey,
  detail: (organizationId: string) =>
    getOrganizationQuery(organizationId).queryKey,
  projects: (organizationId: string) =>
    listProjectsQuery({ organization_id: organizationId }).queryKey,
  members: (organizationId: string) =>
    listOrganizationMembersQuery(organizationId).queryKey,
  profile: (slug: string) =>
    ["identityx", "organizations", "profile", slug] as const,
};

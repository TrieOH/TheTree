import {
  getOrganizationQuery,
  listMyOrganizationsQuery,
  listOrganizationMembersQuery,
  listProjectsQuery,
} from "@gen/queries";
import { organizationKeys } from "./query-keys";

export { organizationKeys };

export function organizationsQueryOptions() {
  return listMyOrganizationsQuery();
}

export function organizationQueryOptions(organizationId: string) {
  return getOrganizationQuery(organizationId);
}

export function organizationProjectsQueryOptions(organizationId: string) {
  return listProjectsQuery({ organization_id: organizationId });
}

export function organizationMembersQueryOptions(organizationId: string) {
  return listOrganizationMembersQuery(organizationId);
}

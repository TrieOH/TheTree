import {
  listMyAuditLogQuery,
  listOrganizationAuditLogQuery,
  listPlatformAuditLogQuery,
  listProjectAuditLogQuery,
} from "@gen/queries";

export const auditKeys = {
  my: () => listMyAuditLogQuery().queryKey,
  project: (projectId: string) => listProjectAuditLogQuery(projectId).queryKey,
  organization: (organizationId: string) =>
    listOrganizationAuditLogQuery(organizationId).queryKey,
  platform: () => listPlatformAuditLogQuery().queryKey,
};

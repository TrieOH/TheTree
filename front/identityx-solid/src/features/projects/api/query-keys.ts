import {
  getProjectLegalIdentityQuery,
  getProjectQuery,
  getProjectTransferQuery,
  getProjectVerificationQuery,
  listActorsQuery,
  listProjectAuditLogQuery,
  listProjectMembersQuery,
  listProjectsQuery,
  listProjectUserBansQuery,
} from "@gen/queries";

export const projectKeys = {
  lists: () => listProjectsQuery().queryKey,
  details: () => getProjectQuery.queryKey,
  detail: (projectId: string) => getProjectQuery(projectId).queryKey,
  actors: (projectId: string) => listActorsQuery(projectId).queryKey,
  members: (projectId: string) => listProjectMembersQuery(projectId).queryKey,
  transfer: (projectId: string) => getProjectTransferQuery(projectId).queryKey,
  verification: (projectId: string) =>
    getProjectVerificationQuery(projectId).queryKey,
  legalIdentity: (projectId: string) =>
    getProjectLegalIdentityQuery(projectId).queryKey,
  bans: (projectId: string) => listProjectUserBansQuery(projectId).queryKey,
  auditLog: (projectId: string) => listProjectAuditLogQuery(projectId).queryKey,
};

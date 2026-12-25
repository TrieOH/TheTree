export const projectKeys = {
  all: ["projects"] as const,
  lists: () => [...projectKeys.all, "list"] as const,
  details: () => [...projectKeys.all, "detail"] as const,
  detail: (projectId: string) => [...projectKeys.details(), projectId] as const,
  actors: (projectId: string) =>
    [...projectKeys.detail(projectId), "actors"] as const,
  members: (projectId: string) =>
    [...projectKeys.detail(projectId), "members"] as const,
  transfer: (projectId: string) =>
    [...projectKeys.detail(projectId), "transfer"] as const,
  verification: (projectId: string) =>
    [...projectKeys.detail(projectId), "verification"] as const,
  legalIdentity: (projectId: string) =>
    [...projectKeys.detail(projectId), "legal-identity"] as const,
  bans: (projectId: string) =>
    [...projectKeys.detail(projectId), "bans"] as const,
  auditLog: (projectId: string) =>
    [...projectKeys.detail(projectId), "audit-log"] as const,
  resources: (projectId: string, section: string) =>
    [...projectKeys.detail(projectId), "resources", section] as const,
};

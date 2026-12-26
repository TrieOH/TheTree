export const auditKeys = {
  all: ["audit"] as const,
  my: () => [...auditKeys.all, "my"] as const,
  project: (projectId: string) =>
    [...auditKeys.all, "project", projectId] as const,
  organization: (organizationId: string) =>
    [...auditKeys.all, "organization", organizationId] as const,
  platform: () => [...auditKeys.all, "platform"] as const,
};

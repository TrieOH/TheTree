export const organizationKeys = {
  all: ["organizations"] as const,
  lists: () => [...organizationKeys.all, "list"] as const,
  details: () => [...organizationKeys.all, "detail"] as const,
  detail: (organizationId: string) =>
    [...organizationKeys.details(), organizationId] as const,
  projects: (organizationId: string) =>
    [...organizationKeys.detail(organizationId), "projects"] as const,
  members: (organizationId: string) =>
    [...organizationKeys.detail(organizationId), "members"] as const,
};

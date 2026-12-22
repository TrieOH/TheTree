export const profileKeys = {
  all: ["profiles"] as const,
  details: () => [...profileKeys.all, "detail"] as const,
  detail: (actorId: string) => [...profileKeys.details(), actorId] as const,
  batch: (actorIds: readonly string[]) =>
    [...profileKeys.all, "batch", ...actorIds] as const,
  projectSchema: (projectId: string) =>
    [...profileKeys.all, "project", projectId, "schema"] as const,
  projectOutdated: (projectId: string) =>
    [...profileKeys.all, "project", projectId, "outdated"] as const,
  projectBatch: (projectId: string, actorIds: readonly string[]) =>
    [...profileKeys.batch(actorIds), projectId] as const,
  publicProfiles: (organization: boolean) =>
    ["public-profile", organization] as const,
  publicProfile: (organization: boolean, handle: string) =>
    ["public-profile", organization, handle] as const,
  publicProjects: (handle: string) => ["public-projects", handle] as const,
  accessibleProjectIds: () => ["accessible-project-ids"] as const,
};

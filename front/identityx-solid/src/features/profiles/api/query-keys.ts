export const profileKeys = {
  all: ["profiles"] as const,
  details: () => [...profileKeys.all, "detail"] as const,
  detail: (actorId: string) => [...profileKeys.details(), actorId] as const,
  batches: () => [...profileKeys.all, "batch"] as const,
  batch: (actorIds: readonly string[]) =>
    [...profileKeys.batches(), "platform", ...actorIds] as const,
  projectSchema: (projectId: string) =>
    [...profileKeys.all, "project", projectId, "schema"] as const,
  projectOutdated: (projectId: string) =>
    [...profileKeys.all, "project", projectId, "outdated"] as const,
  projectBatch: (projectId: string, actorIds: readonly string[]) =>
    [...profileKeys.batches(), "project", projectId, ...actorIds] as const,
  publicProfiles: (organization: boolean) =>
    ["public-profile", organization] as const,
  publicProfile: (organization: boolean, handle: string) =>
    ["public-profile", organization, handle] as const,
  publicProjects: (handle: string) => ["public-projects", handle] as const,
  accessibleProjectIds: () => ["accessible-project-ids"] as const,
};

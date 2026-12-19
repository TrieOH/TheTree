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
};

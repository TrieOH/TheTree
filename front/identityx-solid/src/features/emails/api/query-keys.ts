export const emailKeys = {
  all: ["emails"] as const,
  project: (projectId: string) =>
    [...emailKeys.all, "project", projectId] as const,
};

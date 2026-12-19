export const apiKeyKeys = {
  all: ["api-keys"] as const,
  project: (projectId: string) =>
    [...apiKeyKeys.all, "project", projectId] as const,
};

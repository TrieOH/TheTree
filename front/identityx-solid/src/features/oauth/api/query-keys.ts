export const oauthKeys = {
  all: ["oauth"] as const,
  project: (projectId: string) =>
    [...oauthKeys.all, "project", projectId] as const,
};

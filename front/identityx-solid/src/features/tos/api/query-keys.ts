export const tosKeys = {
  all: ["tos"] as const,
  project: (projectId: string) => [...tosKeys.all, "project", projectId] as const,
  acceptances: (projectId: string) =>
    [...tosKeys.project(projectId), "acceptances"] as const,
};

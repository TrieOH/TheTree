import {
  getPlatformProfileQuery,
  getProjectProfileSchemaQuery,
  listOutdatedProjectProfilesQuery,
} from "@gen/queries";

export const profileKeys = {
  all: ["identityx", "profiles"] as const,
  details: () => getPlatformProfileQuery.queryKey,
  detail: (actorId: string) => getPlatformProfileQuery(actorId).queryKey,
  batches: () => [...profileKeys.all, "batch"] as const,
  batch: (actorIds: readonly string[]) =>
    [...profileKeys.batches(), "platform", ...actorIds] as const,
  projectSchema: (projectId: string) =>
    getProjectProfileSchemaQuery(projectId).queryKey,
  projectOutdated: (projectId: string) =>
    listOutdatedProjectProfilesQuery(projectId).queryKey,
  projectBatch: (projectId: string, actorIds: readonly string[]) =>
    [...profileKeys.batches(), "project", projectId, ...actorIds] as const,
  publicProfiles: (organization: boolean) =>
    ["public-profile", organization] as const,
  publicProfile: (organization: boolean, handle: string) =>
    ["public-profile", organization, handle] as const,
  publicProjects: (handle: string) => ["public-projects", handle] as const,
  accessibleProjectIds: () => ["accessible-project-ids"] as const,
};

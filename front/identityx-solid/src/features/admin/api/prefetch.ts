import { projectApiKeysQueryOptions } from "@/features/api-keys/api";
import { projectEmailTemplatesQueryOptions } from "@/features/emails/api";
import { projectOAuthProvidersQueryOptions } from "@/features/oauth/api";
import { organizationsQueryOptions } from "@/features/organizations/api";
import { projectProfileSchemaQueryOptions } from "@/features/profiles/api/schema";
import {
  projectActorsQueryOptions,
  projectMembersQueryOptions,
  projectQueryOptions,
  projectsQueryOptions,
} from "@/features/projects/api";
import { projectTosQueryOptions } from "@/features/tos/api";
import { appQueryClient } from "@/shared/lib/query-client";

const noop = () => {};

const workspacePrefetchers: Record<string, () => Promise<unknown>> = {
  projects: () => appQueryClient.query(projectsQueryOptions()),
  organizations: () => appQueryClient.query(organizationsQueryOptions()),
};

const projectPrefetchers: Record<string, (id: string) => Promise<unknown>> = {
  actors: (id) => appQueryClient.query(projectActorsQueryOptions(id)),
  members: (id) => appQueryClient.query(projectMembersQueryOptions(id)),
  "api-keys": (id) => appQueryClient.query(projectApiKeysQueryOptions(id)),
  oauth: (id) => appQueryClient.query(projectOAuthProvidersQueryOptions(id)),
  profiles: (id) => appQueryClient.query(projectProfileSchemaQueryOptions(id)),
  emails: (id) => appQueryClient.query(projectEmailTemplatesQueryOptions(id)),
  tos: (id) => appQueryClient.query(projectTosQueryOptions(id)),
  settings: (id) => appQueryClient.query(projectQueryOptions(id)),
};

export function prefetchConsoleSection(sectionId: string, projectId?: string) {
  const promise = projectId
    ? projectPrefetchers[sectionId]?.(projectId)
    : workspacePrefetchers[sectionId]?.();
  void promise?.catch(noop);
}

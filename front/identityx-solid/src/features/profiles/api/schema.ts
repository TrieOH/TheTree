import { assertDataResponse } from "@/shared/lib/api-response";
import {
  batchGetProjectProfiles,
  getProjectProfileSchema,
  listOutdatedProjectProfiles,
} from "@trieoh/identityx-api";
import type {
  ActorProfile,
  ProjectProfileSchema,
} from "@trieoh/identityx-api/schemas";
import { httpStatus } from "@/features/admin/shell/errors";
import { profileKeys } from "./query-keys";

export function projectProfilesBatchQueryOptions(
  projectId: string,
  actorIds: readonly string[],
) {
  const sorted = [...actorIds].sort();
  return {
    queryKey: profileKeys.projectBatch(projectId, sorted),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<Record<string, ActorProfile>> => {
      if (sorted.length === 0) return {};
      const entries: Record<string, ActorProfile> = {};
      // The API takes up to 200 ids at a time.
      for (let start = 0; start < sorted.length; start += 200) {
        const result = await batchGetProjectProfiles(
          projectId,
          { actor_ids: sorted.slice(start, start + 200) },
          { signal },
        );
        const profiles = result.status === 200 ? result.data.items : [];
        for (const profile of profiles) entries[profile.actor_id] = profile;
      }
      return entries;
    },
  };
}

export function projectProfileSchemaQueryOptions(projectId: string) {
  return {
    queryKey: profileKeys.projectSchema(projectId),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<ProjectProfileSchema | null> => {
      try {
        const result = await getProjectProfileSchema(projectId, { signal });
        assertDataResponse(result);
        return result.data;
      } catch (error) {
        if (httpStatus(error) === 404) return null;
        throw error;
      }
    },
  };
}

export function outdatedProjectProfilesQueryOptions(projectId: string) {
  return {
    queryKey: profileKeys.projectOutdated(projectId),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<ActorProfile[]> => {
      const result = await listOutdatedProjectProfiles(projectId, { signal });
      return result.status === 200 ? result.data.items : [];
    },
  };
}

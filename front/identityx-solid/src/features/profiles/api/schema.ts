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
      const result = await batchGetProjectProfiles(
        projectId,
        { actor_ids: sorted },
        { signal },
      );
      if (result.status !== 200) return {};
      const map: Record<string, ActorProfile> = {};
      for (const item of result.data.items) {
        map[item.actor_id] = item;
      }
      return map;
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
      if (result.status !== 200) return [];
      return result.data.items;
    },
  };
}

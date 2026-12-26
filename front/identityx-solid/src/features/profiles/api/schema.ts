import { assertDataResponse } from "@/shared/lib/api-response";
import {
  getProjectProfileSchema,
  listOutdatedProjectProfiles,
} from "@trieoh/identityx-api";
import type {
  ActorProfile,
  ProjectProfileSchema,
} from "@trieoh/identityx-api/schemas";
import { httpStatus } from "@/features/admin/shell/errors";
import { profileKeys } from "./query-keys";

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

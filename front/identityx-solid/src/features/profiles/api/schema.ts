import { getProjectProfileSchema } from "@trieoh/identityx-api";
import type { ProjectProfileSchema } from "@trieoh/identityx-api/schemas";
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
        if (result.status !== 200) throw result;
        return result.data;
      } catch (error) {
        if (httpStatus(error) === 404) return null;
        throw error;
      }
    },
  };
}

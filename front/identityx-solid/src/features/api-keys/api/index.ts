import { assertDataResponse } from "@/shared/lib/api-response";
import { listAPIKeys } from "@trieoh/identityx-api";
import type { APIKey } from "@trieoh/identityx-api/schemas";
import { httpStatus, PanelError } from "@/features/admin/shell/errors";
import { apiKeyKeys } from "./query-keys";

export { apiKeyKeys };

export function projectApiKeysQueryOptions(projectId: string) {
  return {
    queryKey: apiKeyKeys.project(projectId),
    queryFn: async ({ signal }: { signal: AbortSignal }): Promise<APIKey[]> => {
      try {
        const result = await listAPIKeys(projectId, undefined, { signal });
        assertDataResponse(result);
        return result.data.items ?? [];
      } catch (error) {
        if (httpStatus(error) === 405)
          throw new PanelError(
            "This IdentityX server does not support listing API keys. Update the server and retry.",
          );
        throw error;
      }
    },
  };
}

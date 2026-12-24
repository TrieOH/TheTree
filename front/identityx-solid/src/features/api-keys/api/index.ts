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
        const result = await listAPIKeys(projectId, { signal });
        assertDataResponse(result);
        return result.data.items ?? [];
      } catch (error) {
        const status = httpStatus(error);
        if (status === 403)
          throw new PanelError(
            "Only project owners and admins can view API keys.",
          );
        if (status === 404) throw new PanelError("Not found or no access.");
        if (status === 405)
          throw new PanelError(
            "This IdentityX server does not support listing API keys. Update the server and retry.",
          );
        if (status && status >= 500)
          throw new PanelError("The server could not load API keys.");
        throw new PanelError("Could not load API keys.");
      }
    },
  };
}

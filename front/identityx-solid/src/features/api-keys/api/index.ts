import { listAPIKeysQuery } from "@gen/queries";
import { httpStatus, PanelError } from "@/features/admin/shell/errors";
import { apiKeyKeys } from "./query-keys";

export { apiKeyKeys };

export function projectApiKeysQueryOptions(projectId: string) {
  const query = listAPIKeysQuery(projectId);
  return {
    queryKey: query.queryKey,
    queryFn: async ({ signal }: { signal: AbortSignal }) => {
      try {
        return await query.queryFn({ signal });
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

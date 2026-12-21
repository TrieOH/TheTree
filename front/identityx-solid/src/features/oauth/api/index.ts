import { assertDataResponse } from "@/shared/lib/api-response";
import { listProjectOAuthProviders } from "@trieoh/identityx-api";
import type { OAuthProviderOutput } from "@trieoh/identityx-api/schemas";
import { oauthKeys } from "./query-keys";

export { oauthKeys };

export function projectOAuthProvidersQueryOptions(projectId: string) {
  return {
    queryKey: oauthKeys.project(projectId),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<OAuthProviderOutput[]> => {
      const result = await listProjectOAuthProviders(projectId, { signal });
      assertDataResponse(result);
      return result.data.items ?? [];
    },
  };
}

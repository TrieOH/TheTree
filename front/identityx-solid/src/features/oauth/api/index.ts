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
      if (result.status !== 200) throw result;
      return result.data.items ?? [];
    },
  };
}

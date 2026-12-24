import type { QueryClient } from "@trieoh/front-core-solid";
import type { OAuthProviderOutput } from "@trieoh/identityx-api/schemas";
import { oauthKeys } from "./query-keys";

export function syncOAuthProviderCache(
  queryClient: QueryClient,
  projectId: string,
  provider: OAuthProviderOutput,
) {
  queryClient.setQueryData<OAuthProviderOutput[]>(
    oauthKeys.project(projectId),
    (prev) => {
      if (!prev) return [provider];
      const index = prev.findIndex((item) => item.id === provider.id);
      return index < 0
        ? [...prev, provider]
        : prev.map((item) => (item.id === provider.id ? provider : item));
    },
  );
}

export function removeOAuthProviderFromCache(
  queryClient: QueryClient,
  projectId: string,
  providerId: string,
) {
  queryClient.setQueryData<OAuthProviderOutput[]>(
    oauthKeys.project(projectId),
    (prev) => prev?.filter((item) => item.id !== providerId) ?? [],
  );
}

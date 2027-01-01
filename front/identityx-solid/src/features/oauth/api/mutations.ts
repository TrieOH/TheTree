import {
  change,
  createProjectOAuthProviderMutation,
  listProjectOAuthProvidersQuery,
  updateOAuthProviderMutation,
} from "@gen/queries";
import type {
  CreateOAuthProviderRequest,
  OAuthProviderOutput,
  UpdateOAuthProviderRequest,
} from "@trieoh/identityx-api/schemas";
import { appQueryClient } from "@/shared/lib/query-client";

type ProviderInput = CreateOAuthProviderRequest | UpdateOAuthProviderRequest;

function upsert(
  items: OAuthProviderOutput[],
  provider: OAuthProviderOutput,
): OAuthProviderOutput[] {
  const index = items.findIndex((item) => item.id === provider.id);
  return index < 0
    ? [...items, provider]
    : items.map((item) => (item.id === provider.id ? provider : item));
}

export async function saveOAuthProvider(
  projectId: string,
  input: ProviderInput,
  providerId?: string,
) {
  const update = (_input: unknown, saved: OAuthProviderOutput) =>
    saved.id
      ? [change(listProjectOAuthProvidersQuery(projectId), (items) => upsert(items, saved))]
      : [];

  if (providerId) {
    await updateOAuthProviderMutation(appQueryClient, { update }).mutationFn({
      oauthProviderId: providerId,
      data: input,
    });
    return;
  }
  if ("provider" in input) {
    await createProjectOAuthProviderMutation(appQueryClient, { update }).mutationFn({
      projectId,
      data: input,
    });
    return;
  }
  throw new Error("Missing OAuth provider.");
}

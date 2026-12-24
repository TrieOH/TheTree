import { assertDataResponse } from "@/shared/lib/api-response";
import {
  createProjectOAuthProvider,
  updateOAuthProvider,
} from "@trieoh/identityx-api";
import { appQueryClient } from "@/shared/lib/query-client";
import { syncOAuthProviderCache } from "./cache";
import { oauthKeys } from "./query-keys";

type ProviderInput =
  | Parameters<typeof createProjectOAuthProvider>[1]
  | Parameters<typeof updateOAuthProvider>[1];

export async function saveOAuthProvider(
  projectId: string,
  input: ProviderInput,
  providerId?: string,
) {
  const request = () => {
    if (providerId) return updateOAuthProvider(providerId, input);
    if ("provider" in input)
      return createProjectOAuthProvider(projectId, input);
    throw new Error("Missing OAuth provider.");
  };
  const result = await request();
  assertDataResponse(result);
  const { data } = result;
  const queryKey = oauthKeys.project(projectId);
  if (data?.id && appQueryClient.getQueryData(queryKey)) {
    await appQueryClient.cancelQueries({ queryKey, exact: true });
    syncOAuthProviderCache(appQueryClient, projectId, data);
    return;
  }
  await appQueryClient.invalidateQueries({ queryKey, exact: true });
}

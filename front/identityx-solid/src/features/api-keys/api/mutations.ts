import { assertDataResponse } from "@/shared/lib/api-response";
import { createAPIKey } from "@trieoh/identityx-api";
import type { APIKey } from "@trieoh/identityx-api/schemas";
import { appQueryClient } from "@/shared/lib/query-client";
import { apiKeyKeys } from "./query-keys";

export async function issueProjectApiKey(
  projectId: string,
  input: Parameters<typeof createAPIKey>[1],
) {
  const result = await createAPIKey(projectId, input);
  assertDataResponse(result);
  const queryKey = apiKeyKeys.project(projectId);
  await appQueryClient.cancelQueries({ queryKey, exact: true });

  const created = result.data;
  const key = created?.key;
  const cached = appQueryClient.getQueryData<APIKey[]>(queryKey);
  if (key?.id && cached) {
    const others = cached.filter((item) => item.id !== key.id);
    appQueryClient.setQueryData(queryKey, [key, ...others]);
  } else {
    void appQueryClient.invalidateQueries({ queryKey, exact: true });
  }
  if (!created?.raw_key) throw new Error("The API did not return the new key.");
  return created.raw_key;
}

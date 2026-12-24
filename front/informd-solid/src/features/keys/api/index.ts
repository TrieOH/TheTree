import { customInstance, orvalData, orvalItems } from "@trieoh/api-client";
import type { ApiKeyCreateI, ApiKeyCreateResponseI, ApiKeyI } from "../model";

/*
 * The Informd spec has no API key endpoints yet, so there is nothing generated
 * in @trieoh/informd-api. These go through `customInstance`, the same
 * authenticated transport the generated endpoints use (configured in App.tsx).
 * Payloads resolve, errors reject, like the rest of the API layer.
 */

type Response = { data: unknown };

const json = (method: "POST" | "DELETE", body?: unknown) => ({
  method,
  headers: { "Content-Type": "application/json" },
  body: body === undefined ? undefined : JSON.stringify(body),
});

export const apiKeyKeys = {
  all: ["keys"] as const,
};

/** Creates an API key for the current user; the response carries the secret once. */
export const createApiKeyFn = (apiKeyData: ApiKeyCreateI) =>
  customInstance<Response>("/api-keys", json("POST", apiKeyData)).then(
    orvalData<ApiKeyCreateResponseI>,
  );

/** All API keys of the current user. */
export const getAllApiKeysFn = () =>
  customInstance<Response>("/api-keys/bulk", json("POST")).then((response) =>
    // The old endpoint answered with a bare array; accept `{ items }` too.
    Array.isArray(response.data) ? (response.data as ApiKeyI[]) : orvalItems<ApiKeyI>(response),
  );

export const allApiKeysQueryOptions = () => ({
  queryKey: apiKeyKeys.all,
  queryFn: getAllApiKeysFn,
});

/** Revokes an API key. */
export const revokeApiKeyFn = (apiKeyId: string) =>
  customInstance<Response>(`/api-keys/${apiKeyId}`, json("DELETE")).then(orvalData<unknown>);

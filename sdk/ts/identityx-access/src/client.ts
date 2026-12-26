import { createDefaultFetchClient, type DefaultFetchResult } from "@trieoh/envoy-fetch-ts";
import type {
  ApiKeyCreateResponseI,
  ApiKeyI,
  BanI,
  ActorI,
  CreateActorRequestI,
  CreateIdentityXAccessClientConfig,
  CreateApiKeyRequest,
} from "./types";
import { env } from "./env";
import { itemsOf, toFailure, toSuccess } from "./wire";

type FetchClient = ReturnType<typeof createDefaultFetchClient>;

function createClient({ baseURL, apiKey, fetch: fetchImpl }: CreateIdentityXAccessClientConfig) {
  return createDefaultFetchClient({
    baseURL,
    toSuccess,
    toFailure,
    // An adapter is handed the bare path, so it joins the base URL itself.
    ...(fetchImpl
      ? {
          adapter: (path: string, init?: RequestInit) =>
            fetchImpl(`${baseURL.replace(/\/$/, "")}/${path.replace(/^\//, "")}`, init),
        }
      : {}),
    headers: {
      "X-API-Key": apiKey,
    },
  });
}

// Callers get the array; IdentityX sends a list as { items }.
function items<T>(res: DefaultFetchResult<unknown>): DefaultFetchResult<T[]> {
  return res.success ? { ...res, data: itemsOf<T>(res.data) } : res;
}

export class IdentityXAccessClient {
  private readonly client: FetchClient;

  constructor(config: CreateIdentityXAccessClientConfig) {
    this.client = createClient(config);
  }

  /** The keys of the project's users. Check in your app who is asking first. */
  apiKeys = {
    list: (projectId: string, options?: { subjectId?: string }) =>
      this.client
        .get<unknown>(
          `/projects/${projectId}/api_keys${
            options?.subjectId ? `?subject_id=${encodeURIComponent(options.subjectId)}` : ""
          }`,
        )
        .then(items<ApiKeyI>),
    revoke: (projectId: string, apiKeyId: string) =>
      this.client.delete<void>(`/projects/${projectId}/api_keys/${apiKeyId}`),
    create: (projectId: string, payload: CreateApiKeyRequest) =>
      this.client.post<ApiKeyCreateResponseI>(`/projects/${projectId}/api_keys`, payload),
  };

  actors = {
    list: (projectId: string) =>
      this.client.get<unknown>(`/projects/${projectId}/actors`).then(items<ActorI>),
    getById: (projectId: string, actorId: string) =>
      this.client.get<ActorI>(`/projects/${projectId}/actors/${actorId}`),
    getByEmail: (projectId: string, email: string) =>
      this.client.get<ActorI>(
        `/projects/${projectId}/actors/${encodeURIComponent(email)}:by_email`,
      ),
    create: (projectId: string, payload: CreateActorRequestI) =>
      this.client.post<ActorI>(`/projects/${projectId}/actors`, payload),
    /** Bans a user of the project. They read the reason. */
    ban: (projectId: string, actorId: string, reason: string) =>
      this.client.post<BanI>(`/projects/${projectId}/actors/${actorId}/ban`, { reason }),
    /** Lifts a ban that a service made. Only the project's admins lift their own. */
    unban: (projectId: string, actorId: string) =>
      this.client.delete<void>(`/projects/${projectId}/actors/${actorId}/ban`),
  };
}

export function createIdentityXAccessClient(config: CreateIdentityXAccessClientConfig) {
  return new IdentityXAccessClient(config);
}

export const client = new IdentityXAccessClient({
  baseURL: env.BASE_URL,
  apiKey: env.API_KEY,
});

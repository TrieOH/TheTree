export type JsonValue =
  | string
  | number
  | boolean
  | null
  | JsonValue[]
  | { [key: string]: JsonValue };

export interface ApiKey {
  id: string;
  subject_id: string;
  name: string;
  display_prefix: string;
  key_hash: string;
  metadata: JsonValue;
  expires_at?: string;
  revoked_at?: string;
  last_used_at?: string;
  /** Null once that account is gone. */
  created_by?: string | null;
  /** The key a service or machine made this one with. Null when a person made it. */
  created_with?: string | null;
  created_at: string;
}

export interface Actor {
  id: string;
  project_id?: string;
  auth_method: string;
  verified_at?: string;
  email?: string;
  type: string;
  metadata?: JsonValue;
  created_at: string;
  updated_at: string;
  deleted_at?: string;
}

export interface CreateApiKeyRequest {
  /**
   * The user of the project the key is for. IdentityX refuses a request
   * without it, and the key of an IdentityX account.
   */
  subject_id?: string;
  name: string;
  env: string;
  expires_at?: string;
}

export interface CreateApiKeyResponse {
  key?: ApiKey;
  raw_key: string;
}

export interface Ban {
  id: string;
  project_id: string | null;
  actor_id: string | null;
  email: string | null;
  reason: string;
  banned_by: string | null;
  banned_at: string;
}

export interface CreateActorRequest {
  auth_method: string;
  type: string;
  email?: string;
}

export interface IdentityXAccessClientConfig {
  baseURL: string;
  apiKey: string;
  /**
   * Transport for every call. Inject one to add tracing or to adapt the
   * response shape instead of patching `globalThis.fetch`.
   */
  fetch?: typeof fetch;
}

export interface CreateIdentityXAccessClientConfig extends IdentityXAccessClientConfig {}

export interface ApiKeyCreateResponseI extends CreateApiKeyResponse { }
export interface ApiKeyI extends ApiKey { }
export interface BanI extends Ban { }
export interface ActorI extends Actor { }
export interface CreateActorRequestI extends CreateActorRequest { }

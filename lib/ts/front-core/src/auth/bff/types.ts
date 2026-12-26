import type { TokenSubject } from "@trieoh/identityx-sdk-ts";

export interface BffIntrospectResponse {
  has_password?: boolean;
  cred: { id?: string; type: "token" | "api_key" };
  subject: {
    id: string;
    project_id?: string;
    email?: string;
    verified_at?: string;
    type: "human" | "service" | "machine";
    metadata: Record<string, SerializableValue>;
  };
}

export type SerializableValue =
  | string
  | number
  | boolean
  | null
  | SerializableValue[]
  | { [key: string]: SerializableValue };

export type ProxyHttpMethod = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";
export type IdentityXOAuthProvider = "github" | "google";

export interface IdentityXTransportLogEvent {
  layer: "bff-server" | "bff-client";
  operation: string;
  method: string;
  path: string;
  duration_ms: number;
  success: boolean;
  status?: number;
  error_id?: string;
  message?: string;
  /** Caller's trace, so a server span can hang off it. */
  traceparent?: string;
}

export interface IdentityProblem {
  error_id?: string;
  reason?: string;
  contact_email?: string;
  current_version?: string;
  document?: string;
  documents?: string[];
  data_access_token?: string;
  data_access_expires_in?: number;
}

export interface ServerAuthResult extends IdentityProblem {
  has_password?: boolean;
  success: boolean;
  code: number;
  message?: string;
  trace?: string[];
  profile?: TokenSubject | null;
}

export interface ServerSessionSnapshot extends IdentityProblem {
  isAuthenticated: boolean;
  profile: TokenSubject | null;
}

export interface ServerProxyRequest {
  dataAccessToken?: string;
  path: string;
  target?: "api" | "identityx";
  method?: ProxyHttpMethod;
  body?: SerializableValue;
  headers?: Record<string, string>;
}

export interface ServerOperationResult<T extends SerializableValue = SerializableValue>
  extends ServerAuthResult {
  data?: T;
}

export interface ServerProxyResult<T = SerializableValue> extends IdentityProblem {
  has_password?: boolean;
  success: boolean;
  code: number;
  data?: T;
  message?: string;
  trace?: string[];
}

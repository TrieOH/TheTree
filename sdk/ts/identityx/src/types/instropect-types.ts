export type IntrospectCredentialType = "token" | "api_key";
export type IntrospectActorType = "human" | "service" | "machine";

export interface IntrospectCredential {
  /** Applicable for stateful credentials like api keys */
  id?: string;
  type: IntrospectCredentialType;
}

export interface IntrospectSubject {
  id: string;
  project_id?: string;
  email?: string;
  type: IntrospectActorType;
  /** When the email was proven. Null when it wasn't. */
  verified_at?: string | null;
  metadata: Record<string, unknown>;
}

export interface IntrospectResponse {
  has_password?: boolean;
  cred: IntrospectCredential;
  subject: IntrospectSubject;
}
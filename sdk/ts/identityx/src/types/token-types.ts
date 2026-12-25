export interface AuthTokens {
  has_password?: boolean;
  access_token: string;
  refresh_token: string;
  access_expires_at: string;
  refresh_expires_at: string;
  domain: string;
}

export type ActorType = "human" | "service" | "machine";
export type JsonValue =
  | string
  | number
  | boolean
  | null
  | JsonValue[]
  | { [key: string]: JsonValue };

export interface TokenSubject {
  legal_acceptance_due?: string;
  has_password?: boolean;
  id: string;
  project_id: string | null;
  email: string | null;
  verified_at: string | null;
  /** The project's verified domain; absent when it has none. */
  domain?: string;
  type: ActorType;
  metadata: { [key: string]: JsonValue } | null;
}

export interface TokenClaims {
  legal_acceptance_due?: string;
  password_setup_required?: boolean;
  subject: TokenSubject;
  iss: string;
  /** The project ID the token was minted for (the issuer for platform tokens). */
  aud: string | string[];
  exp: number;
  iat: number;
  jti: string;
}

export interface AuthTokenClaims {
  access_data: TokenClaims;
  refresh_expiry_date: string | number;
}

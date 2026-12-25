import type { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { formatTimestamp } from "@/features/domains/model";
import type { DecodedToken, JsonObject } from "./credential";

type Introspect = ReturnType<typeof useAuth>["auth"]["introspect"];

/** Who a credential belongs to, as IdentityX answers. */
export type Identity = Extract<
  Awaited<ReturnType<Introspect>>,
  { success: true }
>["data"];

export interface ClaimRow {
  label: string;
  value: string;
  /** An id or other code, shown in monospace with a copy button. */
  code?: boolean;
}

export interface ClaimGroup {
  title: string;
  rows: ClaimRow[];
}

const UUID = /^[\da-f]{8}(?:-[\da-f]{4}){3}-[\da-f]{12}$/i;

function asObject(value: unknown): JsonObject {
  return typeof value === "object" && value !== null && !Array.isArray(value)
    ? (value as JsonObject)
    : {};
}

function text(value: unknown): string {
  return typeof value === "string" ? value : JSON.stringify(value);
}

function date(value: unknown): string | undefined {
  if (typeof value === "number")
    return formatTimestamp(new Date(value * 1000).toString());
  return typeof value === "string" ? formatTimestamp(value) : undefined;
}

/** Leaves out the rows with nothing to show, and the groups left without rows. */
function groups(
  list: [title: string, rows: [label: string, value: unknown, code?: boolean][]][],
): ClaimGroup[] {
  return list
    .map(([title, rows]) => ({
      title,
      rows: rows
        .filter(([, value]) => value !== undefined && value !== null && value !== "")
        .map(([label, value, code]) => ({ label, value: text(value), code })),
    }))
    .filter((group) => group.rows.length > 0);
}

/** The project whose keys sign the token. Without one, the platform's do. */
export function tokenProject(token: DecodedToken): string | undefined {
  const id = asObject(token.payload.subject).project_id;
  return typeof id === "string" && UUID.test(id) ? id : undefined;
}

export function isRefreshToken(token: DecodedToken) {
  return asObject(token.payload.subject).access_jti !== undefined;
}

const TYPES: Record<string, string> = {
  human: "Person",
  service: "Service",
  machine: "Machine",
};

function subjectRows(subject: JsonObject): [string, unknown, boolean?][] {
  return [
    ["ID", subject.id, true],
    ["Type", TYPES[text(subject.type)] ?? subject.type],
    ["Email", subject.email],
    ["Email verified", date(subject.verified_at)],
    ["Project", subject.project_id ?? "IdentityX platform", Boolean(subject.project_id)],
    ["Domain", subject.domain],
  ];
}

function metadataRows(subject: JsonObject): [string, unknown][] {
  return Object.entries(asObject(subject.metadata));
}

const REGISTERED = new Set(["iss", "aud", "iat", "nbf", "exp", "jti", "subject"]);

export function tokenClaims(token: DecodedToken): ClaimGroup[] {
  const { header, payload } = token;
  const subject = asObject(payload.subject);
  const known = Object.keys(subject).length > 0;
  return groups([
    [
      "Token",
      [
        ["Use", known ? (isRefreshToken(token) ? "Refresh token" : "Access token") : undefined],
        ["Issued", date(payload.iat)],
        ["Not before", date(payload.nbf)],
        ["Expires", date(payload.exp)],
        ["Issuer", payload.iss],
        ["Audience", Array.isArray(payload.aud) ? payload.aud.join(", ") : payload.aud],
        ["ID", payload.jti, true],
        ["Signing key", header.kid, true],
      ],
    ],
    ["Subject", known ? subjectRows(subject) : []],
    ["Metadata", metadataRows(subject)],
    [
      "Other claims",
      Object.entries(payload).filter(([name]) => !REGISTERED.has(name)),
    ],
  ]);
}

export function identityClaims(identity: Identity): ClaimGroup[] {
  const subject: JsonObject = { ...identity.subject };
  return groups([
    [
      "Credential",
      [
        ["Type", identity.cred.type === "api_key" ? "API key" : "Session"],
        ["ID", identity.cred.id, true],
      ],
    ],
    ["Subject", subjectRows(subject)],
    ["Metadata", metadataRows(subject)],
  ]);
}

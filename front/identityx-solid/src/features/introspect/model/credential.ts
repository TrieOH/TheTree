export type JsonObject = Record<string, unknown>;

export interface DecodedToken {
  raw: string;
  /** Header, payload and signature as they were pasted. */
  parts: [string, string, string];
  header: JsonObject;
  payload: JsonObject;
}

export type Credential =
  | { kind: "empty" }
  | { kind: "token"; token: DecodedToken }
  | { kind: "api-key"; key: string }
  | { kind: "unreadable"; reason: string };

/** Drops what usually comes along when copying from a request, like `Bearer`. */
export function cleanCredential(text: string): string {
  return text
    .trim()
    .replace(/^["'`]+|["'`,;]+$/g, "")
    .replace(/^(?:authorization|x-api-key)\s*:\s*/i, "")
    .replace(/^bearer\s+/i, "")
    .replace(/\s+/g, "");
}

/** Bytes of a base64url part, or nothing when it is not one. */
export function base64UrlBytes(part: string) {
  if (!/^[\w-]+$/.test(part)) return undefined;
  try {
    const binary = atob(part.replaceAll("-", "+").replaceAll("_", "/"));
    return Uint8Array.from(binary, (char) => char.charCodeAt(0));
  } catch {
    return undefined;
  }
}

function isObject(value: unknown): value is JsonObject {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function decodeJson(part: string): JsonObject | undefined {
  const bytes = base64UrlBytes(part);
  if (!bytes) return undefined;
  try {
    const value: unknown = JSON.parse(
      new TextDecoder("utf-8", { fatal: true }).decode(bytes),
    );
    return isObject(value) ? value : undefined;
  } catch {
    return undefined;
  }
}

// brand_v1_env_secret, with a secret that may have underscores of its own.
const API_KEY = /^[^\s_.]+_v\d+_[^\s_.]+_[\w-]{32,}$/;

/** Tells a token from an API key, and decodes the token. Nothing leaves the browser. */
export function readCredential(text: string): Credential {
  const raw = cleanCredential(text);
  if (!raw) return { kind: "empty" };
  if (API_KEY.test(raw)) return { kind: "api-key", key: raw };

  const unreadable = (reason: string): Credential => ({
    kind: "unreadable",
    reason,
  });
  const parts = raw.split(".");
  if (parts.length === 5)
    return unreadable(
      "This token is encrypted, so only the app it was made for can read it.",
    );
  const [head, body, signature] = parts;
  if (parts.length !== 3 || !head || !body || signature === undefined)
    return unreadable(
      "A token has three parts separated by dots, and an API key looks like brand_v1_live_….",
    );
  const header = decodeJson(head);
  if (!header) return unreadable("The first part, the header, is damaged.");
  const payload = decodeJson(body);
  if (!payload) return unreadable("The middle part, the payload, is damaged.");
  return {
    kind: "token",
    token: { raw, parts: [head, body, signature], header, payload },
  };
}

export type PieceKind = "plain" | "header" | "payload" | "signature" | "secret";

/** Splits the pasted text for coloring. The pieces always add up to it in length. */
export function credentialPieces(
  text: string,
): { text: string; kind: PieceKind }[] {
  const credential = readCredential(text);
  const raw =
    credential.kind === "token"
      ? credential.token.raw
      : credential.kind === "api-key"
        ? credential.key
        : "";
  const start = raw ? text.indexOf(raw) : -1;
  // A credential broken over several lines is still read, only not colored.
  if (start < 0) return [{ text, kind: "plain" }];

  const before = { text: text.slice(0, start), kind: "plain" as const };
  const after = {
    text: text.slice(start + raw.length),
    kind: "plain" as const,
  };
  if (credential.kind === "token") {
    const [header, payload, signature] = credential.token.parts;
    const dot = { text: ".", kind: "plain" as const };
    return [
      before,
      { text: header, kind: "header" },
      dot,
      { text: payload, kind: "payload" },
      dot,
      { text: signature, kind: "signature" },
      after,
    ];
  }
  const secret = raw.split("_").slice(3).join("_");
  return [
    before,
    { text: raw.slice(0, raw.length - secret.length), kind: "plain" },
    {
      text: "*".repeat(secret.length - 4) + secret.slice(-4),
      kind: "secret",
    },
    after,
  ];
}

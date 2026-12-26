import { base64UrlBytes, type DecodedToken } from "./credential";

export type SignatureCheck =
  | "valid"
  | "invalid"
  /** None of the published keys has the id the token names. */
  | "unknown-key"
  /** Signed in a way IdentityX never uses. */
  | "foreign"
  /** This browser cannot check Ed25519 signatures. */
  | "unsupported";

export type PublicKey = Record<string, unknown>;

export function isIdentityXAlgorithm(token: DecodedToken) {
  return token.header.alg === "EdDSA" && typeof token.header.kid === "string";
}

export function findKey(token: DecodedToken, keys: readonly PublicKey[]) {
  return keys.find((key) => key.kid === token.header.kid);
}

export async function verifySignature(
  token: DecodedToken,
  key: PublicKey,
): Promise<SignatureCheck> {
  const [header, payload, signature] = token.parts;
  const bytes = base64UrlBytes(signature);
  if (!bytes) return "invalid";
  if (key.kty !== "OKP" || key.crv !== "Ed25519" || typeof key.x !== "string")
    return "foreign";
  // Missing on pages served without HTTPS.
  const subtle = globalThis.crypto?.subtle;
  if (!subtle) return "unsupported";
  let publicKey: CryptoKey;
  try {
    publicKey = await subtle.importKey(
      "jwk",
      { kty: "OKP", crv: "Ed25519", x: key.x },
      { name: "Ed25519" },
      false,
      ["verify"],
    );
  } catch {
    return "unsupported";
  }
  const signed = new TextEncoder().encode(`${header}.${payload}`);
  return (await subtle.verify({ name: "Ed25519" }, publicKey, bytes, signed))
    ? "valid"
    : "invalid";
}

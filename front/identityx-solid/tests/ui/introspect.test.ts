// @vitest-environment node
import { beforeAll, describe, expect, it } from "vitest";
import { tokenClaims, tokenProject } from "@/features/introspect/model/claims";
import {
  credentialPieces,
  readCredential,
  type DecodedToken,
} from "@/features/introspect/model/credential";
import {
  isIdentityXAlgorithm,
  verifySignature,
  type PublicKey,
} from "@/features/introspect/model/signature";
import { tokenVerdict } from "@/features/introspect/model/verdict";

const project = "0197a0e2-2222-7000-8000-00000000000a";
const encode = (value: string | Uint8Array<ArrayBuffer>) =>
  Buffer.from(value).toString("base64url");

let keys: CryptoKeyPair;
let publicKey: PublicKey;
beforeAll(async () => {
  keys = (await crypto.subtle.generateKey({ name: "Ed25519" }, true, [
    "sign",
    "verify",
  ])) as CryptoKeyPair;
  publicKey = {
    ...(await crypto.subtle.exportKey("jwk", keys.publicKey)),
    kid: "key-1",
  };
});

async function sign(payload: object, header: object = {}) {
  const body = [
    encode(JSON.stringify({ alg: "EdDSA", kid: "key-1", ...header })),
    encode(JSON.stringify(payload)),
  ].join(".");
  const signature = await crypto.subtle.sign(
    { name: "Ed25519" },
    keys.privateKey,
    new TextEncoder().encode(body),
  );
  return `${body}.${encode(new Uint8Array(signature))}`;
}

function read(text: string): DecodedToken {
  const credential = readCredential(text);
  if (credential.kind !== "token") throw new Error(credential.kind);
  return credential.token;
}

describe("reading a credential", () => {
  it.each([
    (raw: string) => `Bearer ${raw}`,
    (raw: string) => `  "Authorization: Bearer ${raw}",\n`,
    (raw: string) => raw.replace(/(.{40})/g, "$1\n"),
  ])("finds the token in what was pasted (%#)", async (wrap) => {
    const raw = await sign({ subject: { email: "joão@example.test" } });
    expect(read(wrap(raw)).payload).toEqual({
      subject: { email: "joão@example.test" },
    });
  });

  it("knows an API key even when its secret has underscores and hides it", () => {
    const key = `acme_v1_live_${"aB-_".repeat(32)}`;
    expect(readCredential(`X-API-KEY: ${key}`)).toEqual({
      kind: "api-key",
      key,
    });
    const shown = credentialPieces(key)
      .map((piece) => piece.text)
      .join("");
    expect(shown).toBe(`acme_v1_live_${"*".repeat(124)}aB-_`);
  });

  it.each(["hello", "a.b", "a.b.c", "a.b.c.d.e", "e30.W10.x"])(
    "says %s can't be read",
    (text) => {
      expect(readCredential(text).kind).toBe("unreadable");
    },
  );

  it("colors a token without changing its text", async () => {
    const text = `Bearer ${await sign({ a: 1 })} `;
    const pieces = credentialPieces(text);
    expect(pieces.map((piece) => piece.text).join("")).toBe(text);
    expect(pieces.map((piece) => piece.kind)).toContain("signature");
  });
});

describe("checking a token", () => {
  const now = Date.now();
  const inAnHour = Math.floor(now / 1000) + 3600;

  it("accepts a genuine one and refuses it once changed", async () => {
    const raw = await sign({ exp: inAnHour });
    expect(await verifySignature(read(raw), publicKey)).toBe("valid");

    const [header, , signature] = raw.split(".");
    const forged = `${header}.${encode('{"exp":9999999999}')}.${signature}`;
    expect(await verifySignature(read(forged), publicKey)).toBe("invalid");
  });

  it.each(["none", "HS256"])("never trusts alg %s", async (alg) => {
    expect(isIdentityXAlgorithm(read(await sign({}, { alg })))).toBe(false);
  });

  it("tells genuine from still usable", async () => {
    const tone = async (payload: object) =>
      tokenVerdict(read(await sign(payload)), "valid", now).title;
    expect(await tone({ exp: inAnHour })).toBe("Valid signature");
    expect(await tone({ exp: inAnHour - 7200 })).toBe("Expired");
    expect(await tone({ nbf: inAnHour })).toBe("Not active yet");
  });

  it("asks for the keys of the token's own project", async () => {
    const token = read(await sign({ subject: { project_id: project } }));
    expect(tokenProject(token)).toBe(project);
    const odd = read(await sign({ subject: { project_id: "../projects" } }));
    expect(tokenProject(odd)).toBeUndefined();
  });

  it("names refresh tokens and keeps claims it doesn't know", async () => {
    const token = read(
      await sign({ subject: { id: "a", access_jti: "b" }, scope: ["read"] }),
    );
    const rows = tokenClaims(token).flatMap((group) => group.rows);
    expect(rows).toContainEqual({ label: "Use", value: "Refresh token" });
    expect(rows).toContainEqual({ label: "scope", value: '["read"]' });
  });
});

import { createCookieBffSession } from "@trieoh/front-core/auth/bff/cookie-session";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import worker from "../../src/server";

const APP = "https://app.test";
const PASSWORD = "b".repeat(40);
const PROJECT = "project-1";
const SIGN = "/storage/upload";
const PREPROCESS = "/storage/image/preprocess";

const identity = (subject: object = {}, cred = "token") =>
  Response.json({
    subject: { id: "actor-1", type: "human", project_id: PROJECT, ...subject },
    cred: { type: cred },
  });

const inOneHour = () => new Date(Date.now() + 3600_000).toISOString();

const identityx = vi.fn<(url: string, init: RequestInit) => Promise<Response>>();
const moderate = vi.fn();
/** Every write that reaches S3, by object URL. */
const s3 = vi.fn<(url: string, init?: RequestInit) => Promise<Response>>();

const env = {
  VITE_AUTH_API_URL: "https://identityx.test",
  VITE_API_URL: "https://api.test",
  VITE_TRIEOH_AUTH_PROJECT_ID: PROJECT,
  AUTH_SESSION_PASSWORD: PASSWORD,
  IDENTITYX_API: { fetch: identityx },
  AI: { run: moderate },
  S3_ENDPOINT: "https://s3.test",
  S3_BUCKET: "bucket",
  S3_ACCESS_KEY_ID: "test",
  S3_SECRET_ACCESS_KEY: "test",
} as unknown as Env;

async function sessionCookie({ password = PASSWORD, accessExpiresAt = inOneHour() } = {}) {
  const cookie = await createCookieBffSession(new Request(APP), {
    name: "univents-solid-auth",
    password,
  });
  await cookie.session.write({
    domain: "",
    access_token: "access",
    refresh_token: "old.refresh.token",
    access_expires_at: accessExpiresAt,
    refresh_expires_at: inOneHour(),
  });
  return cookie.applyTo(new Response()).headers.get("Set-Cookie")!.split(";")[0];
}

interface Caller {
  cookie?: string;
  origin?: string | null;
}

function post(path: string, body: BodyInit, { cookie, origin = APP }: Caller) {
  const headers = new Headers();
  if (origin) headers.set("Origin", origin);
  if (cookie) headers.set("Cookie", cookie);
  return worker.fetch(new Request(APP + path, { method: "POST", headers, body }), env);
}

const sign = (caller: Caller, filename = "signatures/1-ada.webp") =>
  post(SIGN, JSON.stringify({ filename, contentType: "image/webp", size: 10 }), caller);

function preprocess(caller: Caller, fields: { bytes?: string; path?: string; id?: string } = {}) {
  const { bytes = "pixels", path = "events/1/logo", id = "task-1" } = fields;
  const form = new FormData();
  form.set("file", new File([bytes], "logo.webp", { type: "image/webp" }));
  form.set("path", path);
  form.set("idempotencyKey", id);
  return post(PREPROCESS, form, caller);
}

const keyOf = async (response: Response) => {
  expect(response.status).toBe(200);
  return (await response.json<{ key: string }>()).key;
};

beforeEach(() => {
  vi.resetAllMocks();
  identityx.mockImplementation(async () => identity());
  moderate.mockResolvedValue({ description: "safe" });
  s3.mockImplementation(async () => new Response(null));
  vi.stubGlobal("fetch", (input: RequestInfo | URL, init?: RequestInit) =>
    s3(input instanceof Request ? input.url : String(input), init));
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe.each([
  [SIGN, sign],
  [PREPROCESS, preprocess],
])("who may call POST %s", (_path, upload) => {
  const expectNothingStored = () => {
    expect(moderate).not.toHaveBeenCalled();
    expect(s3).not.toHaveBeenCalled();
  };

  it.each(["https://evil.test", null])("refuses origin %s, even with a session", async (origin) => {
    const response = await upload({ cookie: await sessionCookie(), origin });
    expect(response.status).toBe(403);
    expect(identityx).not.toHaveBeenCalled();
    expectNothingStored();
  });

  it("refuses a request without a session, with an error the screens can read", async () => {
    const response = await upload({});
    expect(response.status).toBe(401);
    expect(await response.json()).toEqual({ error: expect.any(String) });
    expectNothingStored();
  });

  it("refuses a cookie this Worker didn't sign", async () => {
    const response = await upload({ cookie: await sessionCookie({ password: "x".repeat(40) }) });
    expect(response.status).toBe(401);
    expect(identityx).not.toHaveBeenCalled();
    expectNothingStored();
  });

  it("refuses a session IdentityX no longer accepts", async () => {
    identityx.mockImplementation(async () => Response.json({}, { status: 401 }));
    expect((await upload({ cookie: await sessionCookie() })).status).toBe(401);
    expectNothingStored();
  });

  it.each([
    ["another project", { project_id: "other" }, "token"],
    ["no project", { project_id: null }, "token"],
    ["a service", { type: "service" }, "token"],
    ["an API key", {}, "api_key"],
  ])("refuses %s", async (_who, subject, cred) => {
    identityx.mockImplementation(async () => identity(subject, cred));
    expect((await upload({ cookie: await sessionCookie() })).status).toBe(401);
    expectNothingStored();
  });

  it.each([
    ["offline", async () => { throw new Error("offline"); }],
    ["limiting requests", async () => Response.json({}, { status: 429 })],
  ])("doesn't call it a missing session when IdentityX is %s", async (_why, answer) => {
    identityx.mockImplementation(answer);
    expect((await upload({ cookie: await sessionCookie() })).status).toBe(502);
    expectNothingStored();
  });

  it("lets a signed-in user upload", async () => {
    const response = await upload({ cookie: await sessionCookie() });
    expect(await keyOf(response)).toBeTruthy();
    expect(response.headers.get("Set-Cookie")).toBeNull();
  });

  it("hands back the session it refreshed on the way", async () => {
    identityx.mockImplementation(async (url) =>
      url.includes("/auth/introspect")
        ? identity()
        : Response.json({
          access_token: "new-access",
          refresh_token: "new.refresh.token",
          access_expires_at: inOneHour(),
          refresh_expires_at: inOneHour(),
        }));
    const cookie = await sessionCookie({ accessExpiresAt: new Date(0).toISOString() });
    const response = await upload({ cookie });
    expect(response.status).toBe(200);
    expect(response.headers.get("Set-Cookie")).toContain("univents-solid-auth=");
  });
});

describe("where an upload may land", () => {
  it("never signs a write to the key the caller names", async () => {
    const cookie = await sessionCookie();
    const taken = "events/1/logo/task-1-logo.webp";
    const response = await sign({ cookie }, taken);
    const { key, uploadUrl } = await response.json<{ key: string; uploadUrl: string }>();
    expect(key).not.toBe(taken);
    expect(key).toMatch(/^events\/1\/logo\/[a-f0-9-]{36}-task-1-logo\.webp$/);
    expect(new URL(uploadUrl).pathname).toBe(`/bucket/${key}`);
    expect(await keyOf(await sign({ cookie }, taken))).not.toBe(key);
  });

  it.each(["../other/x.webp", "%2e%2e/other/x.webp", ".\t./other/x.webp", "..\\other\\x.webp", "a?b#c/x.webp"])(
    "keeps %j inside the bucket",
    async (filename) => {
      const response = await sign({ cookie: await sessionCookie() }, filename);
      const { key, uploadUrl } = await response.json<{ key: string; uploadUrl: string }>();
      expect(new URL(uploadUrl).pathname).toBe(`/bucket/${key}`);
    },
  );

  it("stores different images apart, even under the same path and idempotency key", async () => {
    const cookie = await sessionCookie();
    const first = await keyOf(await preprocess({ cookie }, { bytes: "original" }));
    const second = await keyOf(await preprocess({ cookie }, { bytes: "replacement" }));
    expect(first).toMatch(/^events\/1\/logo\/task-1-/);
    expect(second).not.toBe(first);
  });

  it("reuses the object when the same upload is retried", async () => {
    const cookie = await sessionCookie();
    const first = await keyOf(await preprocess({ cookie }));
    expect(await keyOf(await preprocess({ cookie }))).toBe(first);
  });

  it("keeps a moderated image inside the bucket", async () => {
    const key = await keyOf(
      await preprocess({ cookie: await sessionCookie() }, { path: "%2e%2e/other" }),
    );
    expect(new URL(s3.mock.calls[0][0]).pathname).toBe(`/bucket/${key}`);
  });
});

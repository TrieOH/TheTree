import { handleSecurity } from "../../src/features/auths/api/security-handler";
import { describe, expect, it, vi } from "vitest";
import type { BffBindings } from "@trieoh/front-core/auth/bff/core";
import { createBffHandler } from "@trieoh/front-core/auth/bff/handler";

const PASSWORD = "b".repeat(40);
const BFF_PATH = "/auth/bff";

const handler = createBffHandler({
  identityX: { baseURL: "https://identityx.test", projectId: "project-1" },
  apiBaseURL: "https://api.test",
  session: { name: "univents-solid-auth", password: PASSWORD, secure: true },
});

const jwt = (payload: Record<string, unknown>) =>
  [
    Buffer.from(JSON.stringify({ alg: "HS256" })).toString("base64url"),
    Buffer.from(JSON.stringify(payload)).toString("base64url"),
    "signature",
  ].join(".");

const tokens = {
  access_token: jwt({
    subject: { id: "actor-1" },
    exp: Math.floor(Date.now() / 1000) + 3600,
  }),
  refresh_token: "refresh.token.value",
  access_expires_at: new Date(Date.now() + 3600_000).toISOString(),
  refresh_expires_at: new Date(Date.now() + 86_400_000).toISOString(),
};

/** Outgoing IdentityX calls, so tests can assert on what the BFF sends. */
const calls: Array<{ url: string; traceparent: string | null }> = [];

const call = (op: string, input?: unknown, cookie?: string, traceparent?: string) =>
  handler(
    new Request(`https://app.test${BFF_PATH}`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        ...(cookie ? { Cookie: cookie } : {}),
        ...(traceparent ? { traceparent } : {}),
      },
      body: JSON.stringify({ op, input }),
    }),
  );

/** IdentityX stand-in: login hands out tokens, everything else echoes. */
const stubIdentityX = () => {
  const spy = vi.fn(async (input: string | URL | Request, init?: RequestInit) => {
    const url = String(input);
    const outgoing = new Headers(init?.headers).get("traceparent");
    calls.push({ url, traceparent: outgoing });
    if (url.includes("/auth/login")) {
      return Response.json(tokens);
    }
    if (url.includes("/auth/introspect")) {
      return Response.json({ cred: { type: "token" } });
    }
    return Response.json({ code: 404, message: `unexpected ${url}` }, { status: 404 });
  });
  calls.length = 0;
  vi.stubGlobal("fetch", spy);
  return spy;
};

describe("BFF handler", () => {
  it("accepts an API key belonging to the configured project", async () => {
    const identity = { subject: { project_id: "project-1" }, cred: { type: "api_key" } };
    stubIdentityX().mockResolvedValueOnce(Response.json(identity));
    const result = await call("introspect", { apiKey: "local" });
    expect(await result.json()).toEqual({ success: true, code: 200, data: identity });
  });

  it.each(["foreign", null, undefined])(
    "rejects API keys with project %s without disclosing the subject",
    async (project_id) => {
      stubIdentityX().mockResolvedValueOnce(Response.json({
        subject: { id: "private", project_id }, cred: { type: "api_key" },
      }));
      const result = await call("introspect", { apiKey: "other" });
      expect(await result.json()).toEqual({
        success: false, code: 401, message: "Invalid API key for this project",
      });
    },
  );

  it("preserves IdentityX errors during API key introspection", async () => {
    stubIdentityX().mockResolvedValueOnce(Response.json({ detail: "Unavailable" }, { status: 503 }));
    const result = await call("introspect", { apiKey: "local" });
    expect(await result.json()).toMatchObject({ success: false, code: 503 });
  });

  it("rejects an unknown operation without touching IdentityX", async () => {
    const spy = stubIdentityX();

    const response = await call("nope", {});

    expect(response.status).toBe(400);
    await expect(response.json()).resolves.toMatchObject({ code: 400 });
    expect(spy).not.toHaveBeenCalled();
  });

  it("rejects a malformed input instead of guessing", async () => {
    stubIdentityX();

    const response = await call("login", { email: "someone@example.test" });

    expect(response.status).toBe(400);
    await expect(response.json()).resolves.toMatchObject({
      message: expect.stringContaining("password"),
    });
  });

  it("issues a signed session cookie on login and trusts it afterwards", async () => {
    stubIdentityX();

    const login = await call("login", {
      email: "someone@example.test",
      password: "secret",
    });
    const setCookie = login.headers.get("Set-Cookie") ?? "";

    expect(login.status).toBe(200);
    expect(setCookie).toContain("univents-solid-auth=");
    expect(setCookie).toContain("HttpOnly");
    // The tokens must not be readable from the cookie itself.
    expect(setCookie).not.toContain(tokens.access_token);

    const cookie = setCookie.split(";")[0];
    const restore = await call("restore", undefined, cookie);

    await expect(restore.json()).resolves.toMatchObject({
      isAuthenticated: true,
      profile: { id: "actor-1" },
    });
  });

  it("treats a tampered cookie as no session", async () => {
    stubIdentityX();

    const login = await call("login", {
      email: "someone@example.test",
      password: "secret",
    });
    const [name, value] = (login.headers.get("Set-Cookie") ?? "").split(";")[0].split("=");
    const forged = `${name}=${value.slice(0, -4)}AAAA`;

    const restore = await call("restore", undefined, forged);

    await expect(restore.json()).resolves.toMatchObject({ isAuthenticated: false });
  });

  it("clears the cookie on logout", async () => {
    stubIdentityX();

    const login = await call("login", {
      email: "someone@example.test",
      password: "secret",
    });
    const cookie = (login.headers.get("Set-Cookie") ?? "").split(";")[0];

    const logout = await call("logout", undefined, cookie);

    expect(logout.headers.get("Set-Cookie")).toContain("Max-Age=0");
  });

  it("carries the caller's trace to IdentityX", async () => {
    stubIdentityX();
    const traceparent = "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01";

    await call("login", { email: "someone@example.test", password: "secret" }, undefined, traceparent);

    expect(calls.map((call) => call.url).some((url) => url.includes("/auth/login"))).toBe(true);
    for (const outgoing of calls) {
      expect(outgoing.traceparent).toBe(traceparent);
    }
  });

  it("refreshes an expired session", async () => {
    const expired = {
      ...tokens,
      access_expires_at: new Date(Date.now() - 1_000).toISOString(),
    };
    const rotated = {
      access_token: jwt({
        subject: { id: "actor-1" },
        exp: Math.floor(Date.now() / 1000) + 3600,
      }),
      refresh_token: "rotated.refresh.token",
      access_expires_at: new Date(Date.now() + 3_600_000).toISOString(),
      refresh_expires_at: new Date(Date.now() + 86_400_000).toISOString(),
    };

    let refreshCalls = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: string | URL | Request) => {
        const url = String(input);
        if (url.includes("/auth/login")) return Response.json(expired);
        if (url.includes("/auth/refresh")) {
          refreshCalls += 1;
          return Response.json(rotated);
        }
        return Response.json({ code: 404, message: `unexpected ${url}` }, { status: 404 });
      }),
    );

    const login = await call("login", {
      email: "someone@example.test",
      password: "secret",
    });
    const cookie = (login.headers.get("Set-Cookie") ?? "").split(";")[0];

    const restore = await call("restore", undefined, cookie);

    expect(refreshCalls).toBe(1);
    await expect(restore.json()).resolves.toMatchObject({ isAuthenticated: true });
    // The rotated session must come back to the browser, not just sit server-side.
    expect(restore.headers.get("Set-Cookie")).toContain("univents-solid-auth=");
  });

  it("shares a single refresh between concurrent requests", async () => {
    const expired = {
      ...tokens,
      access_expires_at: new Date(Date.now() - 1_000).toISOString(),
    };
    const rotated = {
      ...tokens,
      access_token: jwt({
        subject: { id: "actor-1" },
        exp: Math.floor(Date.now() / 1000) + 3600,
      }),
      refresh_token: "rotated.refresh.token",
    };

    let refreshCalls = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: string | URL | Request) => {
        const url = String(input);
        if (url.includes("/auth/login")) return Response.json(expired);
        if (url.includes("/auth/refresh")) {
          refreshCalls += 1;
          // Widen the window so both requests are genuinely in flight.
          await new Promise((resolve) => setTimeout(resolve, 10));
          return Response.json(rotated);
        }
        return Response.json({ code: 404, message: `unexpected ${url}` }, { status: 404 });
      }),
    );

    const login = await call("login", {
      email: "someone@example.test",
      password: "secret",
    });
    const cookie = (login.headers.get("Set-Cookie") ?? "").split(";")[0];

    const [first, second] = await Promise.all([
      call("restore", undefined, cookie),
      call("restore", undefined, cookie),
    ]);

    // Single-use refresh token: a second call would log the user out.
    expect(refreshCalls).toBe(1);
    await expect(first.json()).resolves.toMatchObject({ isAuthenticated: true });
    await expect(second.json()).resolves.toMatchObject({ isAuthenticated: true });
    expect(first.headers.get("Set-Cookie")).toContain("univents-solid-auth=");
    expect(second.headers.get("Set-Cookie")).toContain("univents-solid-auth=");
  });
});

describe("BFF bindings", () => {
  const stub = () => vi.fn(async (_url: string, _init: RequestInit) => Response.json(tokens));
  const call = (bindings: BffBindings | undefined, op: string, input: unknown, cookie = "") =>
    createBffHandler({
      identityX: { baseURL: "https://identityx.test", projectId: "project-1" },
      apiBaseURL: "https://api.test",
      session: { name: "univents-solid-auth", password: PASSWORD, secure: true },
      bindings,
    })(
      new Request(`https://app.test${BFF_PATH}`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "CF-Connecting-IP": "198.51.100.9",
          Cookie: cookie,
        },
        body: JSON.stringify({ op, input }),
      }),
    );
  const credentials = { email: "someone@example.test", password: "secret" };

  it("calls each API through its own binding and names the user's IP", async () => {
    const network = stub();
    vi.stubGlobal("fetch", network);
    const bindings = { identityX: { fetch: stub() }, api: { fetch: stub() } };
    const login = await call(bindings, "login", credentials);
    const cookie = login.headers.get("Set-Cookie")!.split(";", 1)[0];
    await call(bindings, "request", { path: "/events" }, cookie);

    for (const [binding, url] of [
      [bindings.identityX, "https://identityx.test/auth/login"],
      [bindings.api, "https://api.test/events"],
    ] as const) {
      expect(binding.fetch).toHaveBeenCalledOnce();
      const [called, init] = binding.fetch.mock.calls[0]!;
      expect(called.split("?")[0]).toBe(url);
      expect(new Headers(init.headers).get("X-Client-IP")).toBe("198.51.100.9");
    }
    expect(network).not.toHaveBeenCalled();
  });

  it("names no IP without bindings", async () => {
    const network = stub();
    vi.stubGlobal("fetch", network);
    await call(undefined, "login", credentials);
    expect(new Headers(network.mock.calls[0]![1].headers).has("X-Client-IP")).toBe(false);
  });
});

describe("Password setup", () => {
  it("restores password setup and the legal deadline from the token subject", async () => {
    const deadline = "2027-01-31T03:00:00Z";
    const upstream = stubIdentityX();
    upstream.mockResolvedValueOnce(
      Response.json({
        ...tokens,
        access_token: jwt({
          subject: {
            id: "actor-1",
            password_setup_required: true,
            legal_acceptance_due: deadline,
          },
          exp: Math.floor(Date.now() / 1000) + 3600,
        }),
      }),
    );
    const login = await call("completeProviderLogin", {
      provider: "google",
      code: "code",
      state: "state",
    });
    const cookie = login.headers.get("Set-Cookie")!.split(";")[0];
    const restored = await call("restore", undefined, cookie);
    expect(await restored.json()).toMatchObject({
      profile: { has_password: false, legal_acceptance_due: deadline },
    });
  });
  it("replaces the gated OAuth session and keeps both token pairs out of the response", async () => {
    const upstream = stubIdentityX();
    upstream.mockResolvedValueOnce(
      Response.json({ ...tokens, has_password: false }),
    );
    const login = await call("completeProviderLogin", {
      provider: "google",
      code: "code",
      state: "state",
    });
    const snapshot = await login.json();
    expect(snapshot).toMatchObject({
      has_password: false,
      profile: { has_password: false },
    });
    expect(snapshot).not.toHaveProperty("data");
    const cookie = login.headers.get("Set-Cookie")!.split(";")[0];
    const restored = await call("restore", undefined, cookie);
    expect(await restored.json()).toMatchObject({
      profile: { has_password: false },
    });
    upstream.mockResolvedValueOnce(
      Response.json({
        ...tokens,
        has_password: true,
        refresh_token: "new.refresh.token",
      }),
    );
    const updated = await call(
      "setPassword",
      { password: "new-password" },
      cookie,
    );
    const setup = await updated.json();
    expect(setup).toMatchObject({ success: true, has_password: true });
    expect(setup).not.toHaveProperty("data");
    const [url, init] = upstream.mock.calls[1];
    expect(String(url)).toBe("https://identityx.test/auth/set-password");
    expect(new Headers(init?.headers).get("authorization")).toBe(
      "Bearer " + tokens.access_token,
    );
    const fresh = updated.headers.get("Set-Cookie")!.split(";")[0];
    expect(fresh).not.toBe(cookie);
    const after = await call("restore", undefined, fresh);
    expect(await after.json()).toMatchObject({
      profile: { has_password: true },
    });
  });
  it("preserves the RFC problem slug on protected requests", async () => {
    const upstream = stubIdentityX();
    const login = await call("login", {
      email: "a@example.org",
      password: "test",
    });
    const cookie = login.headers.get("Set-Cookie")!.split(";")[0];
    upstream.mockResolvedValueOnce(
      Response.json(
        {
          type: "https://example.org/password-setup-required",
          title: "Set your password",
        },
        { status: 403 },
      ),
    );
    const response = await call(
      "request",
      { target: "identityx", path: "/me/organizations" },
      cookie,
    );
    expect(await response.json()).toMatchObject({
      code: 403,
      error_id: "password-setup-required",
    });
  });
});

describe("IdentityX account restrictions", () => {
  it("keeps the problem slug and recovery fields on login and restore", async () => {
    const upstream = stubIdentityX();
    const failure = {type:"https://identityx.test/problems/project-banned",data_access_token:"limited",data_access_expires_in:300};
    upstream.mockResolvedValueOnce(Response.json(failure,{status:403}));
    const credentials={email:"a@example.test",password:"example"};
    expect(await (await call("login",credentials)).json()).toMatchObject({error_id:"project-banned",data_access_token:"limited",data_access_expires_in:300});
    upstream.mockResolvedValueOnce(Response.json({...tokens,access_expires_at:new Date(0).toISOString()}));
    const login=await call("login",credentials);
    upstream.mockResolvedValueOnce(Response.json({type:"https://identityx.test/problems/account-banned",reason:"Reason",contact_email:"contact@example.test"},{status:403}));
    const restored=await call("restore",undefined,login.headers.get("Set-Cookie")!.split(";")[0]);
    expect(await restored.json()).toMatchObject({isAuthenticated:false,error_id:"account-banned",reason:"Reason",contact_email:"contact@example.test"});
  });
  it("only uses a limited token for IdentityX export and deactivation", async () => {
    const upstream=stubIdentityX();
    const request={target:"identityx",dataAccessToken:"limited"};
    for (const [path,method] of [["/me/export","GET"],["/auth/deactivate","POST"]]) {
      upstream.mockResolvedValueOnce(Response.json({ok:true}));
      const result=await call("request",{...request,path,method});
      expect(await result.json()).toMatchObject({success:true});
      const [url,init]=upstream.mock.calls.at(-1)!;
      expect(url).toBe("https://identityx.test"+path);
      expect(new Headers(init?.headers).get("authorization")).toBe("Bearer limited");
    }
    for (const input of [{path:"/me/export",target:"api"},{path:"/me/organizations"},{path:"/auth/deactivate",method:"GET"}]){
      expect(await (await call("request",{...request,...input})).json()).toMatchObject({code:403});
    }
    expect(upstream).toHaveBeenCalledTimes(2);
  });
  it("passes explicit consent and preserves outdated version details", async () => {
    const upstream=stubIdentityX();
    const credentials={email:"a@example.test",password:"example"};
    const doc={document:"terms",version:"1.0",language:"pt",accepted:true};
    expect((await call("register",{...credentials,documents:[{...doc,accepted:"false"}]})).status).toBe(400);
    upstream.mockResolvedValueOnce(Response.json({type:"https://identityx.test/problems/legal-version-outdated",current_version:"2.0",document:"terms"},{status:409}));
    const result=await call("register",{...credentials,documents:[doc]});
    expect(JSON.parse(String(upstream.mock.calls[0][1]?.body))).toMatchObject({documents:[doc]});
    expect(await result.json()).toMatchObject({error_id:"legal-version-outdated",current_version:"2.0",document:"terms"});
  });
});

describe("Univents account security", () => {
  const actor = "10000000-0000-4000-8000-000000000001";
  const other = "20000000-0000-4000-8000-000000000002";
  const key = "30000000-0000-4000-8000-000000000003";

  const keyFields = { display_prefix: "prefix", revoked_at: null, expires_at: null };
  const ownKey = "40000000-0000-4000-8000-000000000004";

  async function setup(project = "project-1") {
    stubIdentityX();
    const login = await call("login", { email: "someone@example.test", password: "secret" });
    const cookie = login.headers.get("Set-Cookie")!.split(";")[0];
    const upstream = vi.fn(async (url: string, _init: RequestInit) => {
      if (url.endsWith("/auth/introspect")) return Response.json({
        subject: { type: "human", id: actor, project_id: project }, cred: { type: "token" },
      });
      if (url.includes("?subject_id=")) return Response.json({
        items: [
          { ...keyFields, subject_id: other, id: key, name: "private" },
          { ...keyFields, subject_id: actor, id: ownKey, name: "own", raw_key: "never expose" },
        ],
      });
      if (url.endsWith("/api_keys")) return Response.json({ raw_key: "once", key: { subject_id: actor } });
      return new Response(null, { status: 204 });
    });
    vi.stubGlobal("fetch", upstream);
    const env = {
      VITE_AUTH_API_URL: "https://identityx.test",
      VITE_API_URL: "https://api.test",
      VITE_TRIEOH_AUTH_PROJECT_ID: "project-1",
      AUTH_SESSION_PASSWORD: PASSWORD,
      IDENTITYX_ACCESS_API_KEY: "service",
    } as unknown as Env;
    const post = (body: object, origin = "https://app.test") => handleSecurity(
      new Request("https://app.test/api/account/security", {
        method: "POST", headers: { Cookie: cookie, Origin: origin, "Content-Type": "application/json" },
        body: JSON.stringify(body),
      }), env);
    return { post, upstream };
  }

  it("rejects invalid requests before contacting IdentityX", async () => {
    const { post, upstream } = await setup();
    for (const body of [
      { action: "create", name: "   " },
      { action: "create", name: 42 },
      { action: "revoke", id: "invalid" },
      { action: "password", current_password: false, new_password: "replacement" },
      { action: "list", target: other },
    ]) {
      expect((await post(body)).status).toBe(400);
    }
    expect(upstream).not.toHaveBeenCalled();
  });

  it("rejects malformed key records before deleting anything", async () => {
    const { post, upstream } = await setup();
    upstream.mockResolvedValueOnce(Response.json({
      subject: { type: "human", id: actor, project_id: "project-1" },
      cred: { type: "token" },
    })).mockResolvedValueOnce(Response.json({
      items: [{ subject_id: actor, id: ownKey, name: 42 }],
    }));
    expect((await post({ action: "revoke", id: ownKey })).status).toBe(502);
    expect(upstream).toHaveBeenCalledTimes(2);
  });

  it("blocks other projects and cross-origin requests before using the service key", async () => {
    const { post, upstream } = await setup("foreign");
    expect((await post({ action: "list" }, "https://other.test")).status).toBe(403);
    expect((await post({ action: "list" })).status).toBe(401);
    expect(upstream).toHaveBeenCalledTimes(1);
  });

  it("scopes creation and deletion to the session, even with an unfiltered response", async () => {
    const { post, upstream } = await setup();
    expect((await post({ action: "ban", target: other, reason: "test" })).status).toBe(400);
    expect((await post({ action: "list", target: other })).status).toBe(400);
    expect((await post({ action: "revoke", id: key })).status).toBe(404);
    expect(upstream.mock.calls.some(([, init]) => init.method === "DELETE")).toBe(false);
    const created = await post({ action: "create", name: "App", subject_id: other });
    expect(await created.json()).toEqual({ raw_key: "once" });
    const init = upstream.mock.calls.at(-1)![1];
    expect(JSON.parse(String(init.body)).subject_id).toBe(actor);
    expect(new Headers(init.headers).get("X-API-Key")).toBe("service");
    expect(created.headers.get("Cache-Control")).toContain("no-store");
  });

  it("only lists and revokes keys owned by the session user", async () => {
    const { post, upstream } = await setup();
    const list = await post({ action: "list" });
    expect(await list.json()).toEqual({ items: [{ ...keyFields, id: ownKey, name: "own" }] });
    expect(upstream).toHaveBeenLastCalledWith(
      expect.stringContaining("/api_keys?subject_id=" + actor), expect.anything(),
    );
    expect((await post({ action: "revoke", id: ownKey })).status).toBe(200);
    expect(upstream).toHaveBeenLastCalledWith(
      expect.stringContaining("/api_keys/" + ownKey), expect.objectContaining({ method: "DELETE" }),
    );
  });

  it("changes passwords with the user's bearer token and clears the session", async () => {
    const { post, upstream } = await setup();
    const body = { current_password: "previous", new_password: "replacement", revoke_api_keys: true };
    const response = await post({ action: "password", ...body });
    expect(response.status).toBe(200);
    expect(response.headers.get("Set-Cookie")).toContain("Max-Age=0");
    const init = upstream.mock.calls.at(-1)![1];
    expect(JSON.parse(String(init.body))).toEqual(body);
    expect(new Headers(init.headers).get("Authorization")).toBe("Bearer " + tokens.access_token);
  });
});

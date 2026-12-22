import { env } from "cloudflare:workers";
import { BFF_PATH } from "@trieoh/front-core/auth/bff/constants";
import { afterEach, expect, it, vi } from "vitest";
import worker from "../../src/server";

afterEach(() => vi.unstubAllGlobals());

const origin = "https://identityx.example";

function call(op: string, input?: unknown, cookie?: string, requestOrigin = origin) {
  return worker.fetch(new Request(origin + BFF_PATH, {
    method: "POST",
    headers: {
      Origin: requestOrigin,
      "Content-Type": "application/json",
      ...(cookie ? { Cookie: cookie } : {}),
    },
    body: JSON.stringify({ op, input }),
  }), env);
}

it("keeps the login token pair in an HttpOnly cookie and proxies authenticated requests", async () => {
  const expiration = Date.now() + 300_000;
  const subject = { id: "platform-user", project_id: null };
  const claims = btoa(JSON.stringify({ exp: expiration / 1000, subject }));
  const accessToken = `header.${claims}.signature`;
  const upstream = vi.fn(async (url: string, init?: RequestInit) => {
    if (new URL(url).pathname === "/auth/login") {
      return Response.json({
        access_token: accessToken,
        refresh_token: "private-refresh",
        access_expires_at: new Date(expiration).toISOString(),
        refresh_expires_at: new Date(expiration).toISOString(),
      });
    }

    expect(new Headers(init?.headers).get("Authorization")).toBe(`Bearer ${accessToken}`);
    if (new URL(url).pathname === "/auth/logout-all") return new Response(null, { status: 204 });
    expect(new URL(url).pathname).toBe("/projects");
    return Response.json({ items: [] });
  });
  vi.stubGlobal("fetch", upstream);

  const login = await call("login", { email: "user@example.org", password: "sample" });
  const setCookie = login.headers.get("Set-Cookie");
  expect(setCookie).toContain("HttpOnly");
  expect(setCookie).toContain("Secure");
  expect(setCookie).toContain("SameSite=Lax");
  await expect(login.json()).resolves.toStrictEqual({ success: true, code: 200, profile: subject });

  const cookie = setCookie!.split(";", 1)[0];
  await expect((await call("restore", undefined, cookie)).json()).resolves.toEqual({
    isAuthenticated: true,
    profile: subject,
  });
  const projects = await call("request", { path: "/projects" }, cookie);
  await expect(projects.json()).resolves.toMatchObject({ data: { items: [] }, success: true });

  const logoutAll = await call("request", { path: "/auth/logout-all", method: "POST" }, cookie);
  expect(logoutAll.headers.get("Set-Cookie")).toContain("Max-Age=0");
});

it("blocks credential endpoints on the generic proxy and rejects cross-origin requests", async () => {
  const upstream = vi.fn();
  vi.stubGlobal("fetch", upstream);

  const rawLogin = await call("request", { path: "/auth/login", method: "POST" });
  await expect(rawLogin.json()).resolves.toMatchObject({ code: 403 });
  const crossOrigin = await call("logout", undefined, undefined, "https://other.example");
  expect(crossOrigin.status).toBe(403);
  expect(upstream).not.toHaveBeenCalled();
});

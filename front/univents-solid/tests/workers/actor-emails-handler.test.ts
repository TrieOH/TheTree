import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createCookieBffSession } from "@trieoh/front-core/auth/bff/cookie-session";
import { clearActorCache } from "@/features/events/api/actor-emails-handler";
import worker from "../../src/server";

const PASSWORD = "b".repeat(40);
const APP = "https://app.test";
const EVENT = "10000000-0000-4000-8000-000000000001";
const OTHER_EVENT = "20000000-0000-4000-8000-000000000002";
const ALICE = "30000000-0000-4000-8000-000000000003";
const BOB = "40000000-0000-4000-8000-000000000004";

const emails: Record<string, string> = { [ALICE]: "alice@example.com", [BOB]: "bob@example.com" };

/** Who may read each event's members, by access token: the Univents API's rule. */
const events: Record<string, { staff: string; members: string[] }> = {
  [EVENT]: { staff: "alice-token", members: [ALICE] },
  [OTHER_EVENT]: { staff: "bob-token", members: [BOB] },
};

const univents = vi.fn(async (url: string, init: RequestInit) => {
  const token = new Headers(init.headers).get("Authorization")?.replace("Bearer ", "");
  if (!token || token === "revoked-token") return Response.json({}, { status: 401 });
  const event = events[/^https:\/\/api\.test\/events\/([^/]+)\/members$/.exec(url)?.[1] ?? ""];
  if (!event) return Response.json({}, { status: 404 });
  if (event.staff !== token) return Response.json({}, { status: 403 });
  return Response.json({ items: event.members.map((user_id) => ({ user_id, role: "staff" })) });
});

const refreshed = {
  domain: "",
  access_token: "alice-token",
  refresh_token: "new.refresh.token",
  access_expires_at: new Date(Date.now() + 3600_000).toISOString(),
  refresh_expires_at: new Date(Date.now() + 86_400_000).toISOString(),
};
const identityxBinding = vi.fn(async (_url: string, _init: RequestInit) =>
  Response.json({}, { status: 401 }));

/** The lookups made with the secret key. */
const identityx = vi.fn(async (url: string, init: RequestInit) => {
  const { actor_ids } = JSON.parse(String(init.body)) as { actor_ids: string[] };
  if (url.endsWith("/profiles:batch"))
    return Response.json({
      items: actor_ids.map((actor_id) => ({ actor_id, pfp_url: `https://img.test/${actor_id}` })),
    });
  return Response.json({ items: actor_ids.map((id) => ({ id, email: emails[id] })) });
});

const env = {
  VITE_AUTH_API_URL: "https://identityx.test",
  VITE_API_URL: "https://api.test",
  VITE_TRIEOH_AUTH_PROJECT_ID: "proj-123",
  AUTH_SESSION_PASSWORD: PASSWORD,
  IDENTITYX_ACCESS_API_KEY: "secret-key-123",
  IDENTITYX_API: { fetch: identityxBinding },
  UNIVENTS_API: { fetch: univents },
} as unknown as Env;

async function sessionCookie(accessToken: string, password = PASSWORD) {
  const cookie = await createCookieBffSession(new Request(APP), {
    name: "univents-solid-auth",
    password,
  });
  await cookie.session.write({ ...refreshed, access_token: accessToken, refresh_token: "old.refresh.token" });
  return cookie.applyTo(new Response()).headers.get("Set-Cookie")!.split(";")[0];
}

const post = (body: unknown, options: { cookie?: string; origin?: string | null } = {}) => {
  const headers = new Headers({ "Content-Type": "application/json" });
  const { cookie, origin = APP } = options;
  if (origin) headers.set("Origin", origin);
  if (cookie) headers.set("Cookie", cookie);
  return worker.fetch(
    new Request(`${APP}/api/actors/emails`, { method: "POST", headers, body: JSON.stringify(body) }),
    env,
  );
};

const alice = { [ALICE]: { email: "alice@example.com", pfp_url: `https://img.test/${ALICE}` } };

describe("POST /api/actors/emails", () => {
  beforeEach(() => {
    clearActorCache();
    vi.clearAllMocks();
    vi.stubGlobal("fetch", identityx);
  });
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it.each(["https://evil.test", null])("refuses origin %s, even with a session", async (origin) => {
    const cookie = await sessionCookie("alice-token");
    const res = await post({ eventId: EVENT }, { cookie, origin });
    expect(res.status).toBe(403);
    expect(univents).not.toHaveBeenCalled();
    expect(identityx).not.toHaveBeenCalled();
  });

  it("refuses a request without a session", async () => {
    const res = await post({ eventId: EVENT });
    expect(res.status).toBe(401);
    expect(univents).not.toHaveBeenCalled();
    expect(identityx).not.toHaveBeenCalled();
  });

  it("refuses a session cookie it did not sign", async () => {
    const cookie = await sessionCookie("alice-token", "x".repeat(40));
    expect((await post({ eventId: EVENT }, { cookie })).status).toBe(401);
    expect(identityx).not.toHaveBeenCalled();
  });

  it("refuses a session that was revoked", async () => {
    const cookie = await sessionCookie("revoked-token");
    expect((await post({ eventId: EVENT }, { cookie })).status).toBe(401);
    expect(identityx).not.toHaveBeenCalled();
  });

  it.each([
    { actorIds: [ALICE] },
    { eventId: "../me" },
    { eventId: [EVENT] },
    null,
  ])("rejects the body %j", async (body) => {
    const cookie = await sessionCookie("alice-token");
    expect((await post(body, { cookie })).status).toBe(400);
    expect(univents).not.toHaveBeenCalled();
    expect(identityx).not.toHaveBeenCalled();
  });

  it("returns the members of an event the caller works on", async () => {
    const res = await post({ eventId: EVENT }, { cookie: await sessionCookie("alice-token") });
    expect(res.status).toBe(200);
    expect(res.headers.get("Cache-Control")).toContain("no-store");
    expect(await res.json()).toEqual(alice);
  });

  it("ignores IDs sent by the browser", async () => {
    const cookie = await sessionCookie("alice-token");
    const res = await post({ eventId: EVENT, actorIds: [BOB] }, { cookie });
    expect(await res.json()).toEqual(alice);
    for (const [, init] of identityx.mock.calls)
      expect(JSON.parse(String(init.body))).toEqual({ actor_ids: [ALICE] });
  });

  it("refuses someone signed in without a role in the event, even when the email is cached", async () => {
    const allowed = await sessionCookie("alice-token");
    expect((await post({ eventId: EVENT }, { cookie: allowed })).status).toBe(200);
    const lookups = identityx.mock.calls.length;

    const res = await post({ eventId: EVENT }, { cookie: await sessionCookie("bob-token") });
    expect(res.status).toBe(403);
    expect(await res.text()).not.toContain("alice@example.com");

    // Alice's next read comes from the cache, but still asks for permission.
    const again = await post({ eventId: EVENT }, { cookie: allowed });
    expect(await again.json()).toEqual(alice);
    expect(identityx).toHaveBeenCalledTimes(lookups);
    expect(univents).toHaveBeenCalledTimes(3);
  });

  it("hands the browser the renewed session", async () => {
    identityxBinding.mockResolvedValueOnce(Response.json(refreshed));
    const res = await post({ eventId: EVENT }, { cookie: await sessionCookie("revoked-token") });
    expect(await res.json()).toEqual(alice);
    expect(res.headers.get("Set-Cookie")).toContain("univents-solid-auth=");
  });
});

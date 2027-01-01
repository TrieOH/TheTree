import { Schema } from "effect";
import { openBffSession } from "@trieoh/front-core/auth/bff/handler";
import { bffConfig } from "@/features/auths/api/bff-handler";
import { privateJsonResponse } from "@/shared/lib/http-cache";

const isActorEmailsRequest = Schema.is(
  Schema.Struct({ eventId: Schema.String.check(Schema.isGUID()) }),
);
const decodeMembers = Schema.decodeUnknownSync(
  Schema.Struct({
    items: Schema.NullOr(Schema.Array(Schema.Struct({ user_id: Schema.String }))),
  }),
);

export interface ActorRecord {
  email: string | null;
  pfp_url: string | null;
}

export type ActorEmailsMap = Record<string, ActorRecord>;

// In-memory cache per worker isolate with 5-minute TTL to protect IdentityX rate limits.
// It is shared by every caller, so only look up IDs the caller is allowed to see.
const ACTOR_CACHE = new Map<string, { record: ActorRecord; expiresAt: number }>();
const CACHE_TTL_MS = 5 * 60 * 1000; // 5 minutes

export function clearActorCache(): void {
  ACTOR_CACHE.clear();
}

/**
 * Returns the emails and avatars of an event's members, read from IdentityX with
 * a key the browser never sees. The caller names the event, not the people: the
 * Univents API, asked with the caller's own session, decides whether they may
 * see its members and who those are.
 */
export async function handleActorEmailsRequest(
  request: Request,
  env: Env,
  ctx?: ExecutionContext,
): Promise<Response> {
  if (request.method !== "POST") {
    return new Response("Method not allowed", { status: 405 });
  }
  if (request.headers.get("Origin") !== new URL(request.url).origin) {
    return privateJsonResponse({ error: "Invalid request origin" }, { status: 403 });
  }

  const input = await request.json<unknown>().catch(() => null);
  if (!isActorEmailsRequest(input)) {
    return privateJsonResponse({ error: "Invalid request: eventId required" }, { status: 400 });
  }

  const { bff, cookie } = await openBffSession(request, bffConfig(env, ctx));
  // Reading the members may refresh or end the session, so every answer from
  // here on has to carry the cookie.
  const reply = (data: unknown, status = 200) =>
    cookie.applyTo(privateJsonResponse(data, { status }));

  if (!cookie.session.read()?.tokens) return reply({ error: "Unauthenticated" }, 401);

  try {
    const members = await bff.request({
      target: "api",
      method: "GET",
      path: `/events/${input.eventId}/members`,
    });
    if (!members.success) return reply({ error: "Members unavailable" }, members.code);

    const { items } = decodeMembers(members.data);
    const actorIds = [...new Set((items ?? []).map((member) => member.user_id))];
    return reply(await lookupActors(actorIds, env));
  } catch (err) {
    console.error("[actor-emails] lookup failed", err);
    return reply({ error: "Internal server error" }, 500);
  }
}

/** Reads actors through the shared cache. The caller must already be allowed to see them. */
async function lookupActors(actorIds: string[], env: Env): Promise<ActorEmailsMap> {
  const now = Date.now();
  const resultEntries: [string, ActorRecord][] = [];
  const missingIds: string[] = [];

  // Check in-memory cache first
  for (const actorId of actorIds) {
    const cached = ACTOR_CACHE.get(actorId);
    if (cached && cached.expiresAt > now) {
      resultEntries.push([actorId, cached.record]);
    } else {
      missingIds.push(actorId);
    }
  }

  // If everything was cached, return immediately
  if (missingIds.length === 0) {
    return Object.fromEntries(resultEntries);
  }

  const baseURL = (env.VITE_AUTH_API_URL || "https://identityx.test").replace(/\/+$/, "");
  const projectId = env.VITE_TRIEOH_AUTH_PROJECT_ID;
  const apiKey = env.IDENTITYX_ACCESS_API_KEY;

  if (!projectId || !apiKey) {
    console.warn("[actor-emails] missing projectId or apiKey in server env");
    return Object.fromEntries(resultEntries);
  }

  // Batch-fetch all missing profiles and actors in parallel (chunked at 200)
  // instead of N individual /actors/{id} or /profile calls.
  const profilesByActor = new Map<string, string | null>();
  const emailsByActor = new Map<string, string | null>();
  const chunks: string[][] = [];
  for (let i = 0; i < missingIds.length; i += 200) {
    chunks.push(missingIds.slice(i, i + 200));
  }

  await Promise.all(
    chunks.map(async (chunk) => {
      const [profileRes, actorRes] = await Promise.all([
        fetch(`${baseURL}/projects/${projectId}/profiles:batch`, {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            Accept: "application/json",
          },
          body: JSON.stringify({ actor_ids: chunk }),
        }).catch(() => null),
        fetch(`${baseURL}/projects/${projectId}/actors:batch`, {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            "X-API-Key": apiKey,
            Accept: "application/json",
          },
          body: JSON.stringify({ actor_ids: chunk }),
        }).catch(() => null),
      ]);

      if (profileRes?.ok) {
        const data = (await profileRes.json().catch(() => null)) as {
          items?: Array<{ actor_id?: string; pfp_url?: string | null }>;
        } | null;
        for (const item of data?.items ?? []) {
          if (item.actor_id) {
            profilesByActor.set(item.actor_id, item.pfp_url ?? null);
          }
        }
      }

      if (actorRes?.ok) {
        const data = (await actorRes.json().catch(() => null)) as {
          items?: Array<{ id?: string; email?: string | null }>;
        } | null;
        for (const item of data?.items ?? []) {
          if (item.id) {
            emailsByActor.set(item.id, item.email ?? null);
          }
        }
      }
    }),
  );

  const expiresAt = Date.now() + CACHE_TTL_MS;
  for (const actorId of missingIds) {
    const email = emailsByActor.get(actorId) ?? null;
    const pfp_url = profilesByActor.get(actorId) ?? null;

    if (!email && !pfp_url) {
      console.warn("[actor-emails] lookup found no email or profile", { actorId });
      continue;
    }

    const record: ActorRecord = { email, pfp_url };
    ACTOR_CACHE.set(actorId, { record, expiresAt });
    resultEntries.push([actorId, record]);
  }

  return Object.fromEntries(resultEntries);
}

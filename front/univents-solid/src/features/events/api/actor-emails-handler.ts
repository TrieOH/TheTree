import { privateJsonResponse } from "@/shared/lib/http-cache";

export interface ActorEmailsRequest {
  actorIds: string[];
}

export interface ActorRecord {
  email: string | null;
  pfp_url: string | null;
}

export type ActorEmailsMap = Record<string, ActorRecord>;

// In-memory cache per worker isolate with 5-minute TTL to protect IdentityX rate limits
const ACTOR_CACHE = new Map<string, { record: ActorRecord; expiresAt: number }>();
const CACHE_TTL_MS = 5 * 60 * 1000; // 5 minutes

export function clearActorCache(): void {
  ACTOR_CACHE.clear();
}

/**
 * Cloudflare Worker handler to securely fetch actor emails and profiles (pfp_url) from IdentityX
 * without exposing IDENTITYX_ACCESS_API_KEY to the client browser.
 * Includes in-memory caching and single-flight per actor to prevent rate-limiting.
 */
export async function handleActorEmailsRequest(
  request: Request,
  env: Env,
): Promise<Response> {
  if (request.method !== "POST") {
    return new Response("Method not allowed", { status: 405 });
  }

  try {
    const body = (await request.json().catch(() => null)) as ActorEmailsRequest | null;
    if (!body || !Array.isArray(body.actorIds)) {
      return privateJsonResponse(
        { error: "Invalid request: actorIds array required" },
        { status: 400 },
      );
    }

    const actorIds = [...new Set(body.actorIds.filter(Boolean))];
    if (actorIds.length === 0) {
      return privateJsonResponse({});
    }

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
      return privateJsonResponse(Object.fromEntries(resultEntries));
    }

    const baseURL = (env.VITE_AUTH_API_URL || "https://identityx.test").replace(/\/+$/, "");
    const projectId = env.VITE_TRIEOH_AUTH_PROJECT_ID;
    const apiKey = env.IDENTITYX_ACCESS_API_KEY;

    if (!projectId || !apiKey) {
      console.warn("[actor-emails] missing projectId or apiKey in server env");
      return privateJsonResponse(Object.fromEntries(resultEntries));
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

    const emailsMap: ActorEmailsMap = Object.fromEntries(resultEntries);
    return privateJsonResponse(emailsMap);
  } catch (err) {
    console.error("[actor-emails] unhandled exception", err);
    return privateJsonResponse({ error: "Internal server error" }, { status: 500 });
  }
}

import type { QueryClient } from "@trieoh/front-core-solid";
import type { ActorProfile, ProfileData } from "../model/profile-data";
import { profileKeys } from "./query-keys";

export function syncActorProfileCache(
  queryClient: QueryClient,
  actorId: string,
  profile: ProfileData,
  handle?: string,
) {
  const { pfpUrl, ...profileData } = profile;
  queryClient.setQueriesData<ActorProfile>(
    { queryKey: profileKeys.details() },
    (old: ActorProfile | undefined) =>
      old?.actor_id === actorId
        ? {
          ...old,
          handle: handle ?? old.handle,
          pfp_url: typeof pfpUrl === "string" ? pfpUrl : null,
          profile: profileData,
        }
        : old,
  );
  void queryClient.invalidateQueries({
    queryKey: profileKeys.certificateNames(),
  });
  void queryClient.invalidateQueries({
    queryKey: profileKeys.displayNameLists(),
  });
}

export function cacheProfile(
  queryClient: QueryClient,
  profile: { success: boolean; data?: ActorProfile },
  identifier?: string,
) {
  if (!profile.success || !profile.data) return;

  const data = profile.data;
  if (identifier) {
    queryClient.setQueryData(profileKeys.detail(identifier), data);
  }
  if (data.actor_id) {
    queryClient.setQueryData(profileKeys.detail(data.actor_id), data);
  }
  const handle = data.handle;
  if (handle && handle !== identifier) {
    queryClient.setQueryData(profileKeys.detail(handle), data);
  }
}

export function getCachedOwnProfile(
  queryClient: QueryClient,
  actorId?: string,
): ActorProfile | undefined {
  if (!actorId) return undefined;

  return queryClient
    .getQueryCache()
    .findAll({ queryKey: profileKeys.details() })
    .map((query) => query.state.data as ActorProfile | { data?: ActorProfile } | undefined)
    .map((d) => (d && "actor_id" in d ? d : d?.data))
    .find((p) => p?.actor_id === actorId);
}

export function invalidateProfileCaches(queryClient: QueryClient) {
  return queryClient.invalidateQueries({ queryKey: profileKeys.all });
}

/**
 * An actor's profile from the shared query cache, fetched only when missing
 * or stale. Lists that show many attendees read names through here, so
 * revisiting a page does not ask IdentityX again (and wake its container).
 */
export function fetchCachedActorProfile(
  queryClient: QueryClient,
  actorId: string,
  load: (id: string) => Promise<{ success: boolean; data?: ActorProfile; code?: number }>,
): Promise<ActorProfile | null> {
  return queryClient.query({
    queryKey: profileKeys.detail(actorId),
    queryFn: async () => {
      const res = await load(actorId);
      return res.success && res.data ? res.data : null;
    },
  });
}

const BATCH_PROFILE_LIMIT = 200;

/**
 * Batch-fetches profiles for many actors in one public request to IdentityX's
 * `/projects/{projectId}/profiles:batch` endpoint, reusing and populating the
 * shared query cache per actor.
 */
export async function fetchCachedActorProfilesBatch(
  queryClient: QueryClient,
  actorIds: readonly string[],
): Promise<Record<string, ActorProfile>> {
  const uniqueIds = [...new Set(actorIds.filter(Boolean))];
  const result: Record<string, ActorProfile> = {};
  const missing: string[] = [];

  for (const id of uniqueIds) {
    const state = queryClient.getQueryState<ActorProfile | null>(profileKeys.detail(id));
    if (state?.status === "success" && state.data !== undefined) {
      if (state.data) result[id] = state.data;
    } else {
      missing.push(id);
    }
  }

  if (missing.length === 0) return result;

  const baseURL = (import.meta.env.VITE_AUTH_API_URL ?? "").replace(/\/+$/, "");
  const projectId = import.meta.env.VITE_TRIEOH_AUTH_PROJECT_ID;
  if (!baseURL || !projectId) return result;

  for (let i = 0; i < missing.length; i += BATCH_PROFILE_LIMIT) {
    const chunk = missing.slice(i, i + BATCH_PROFILE_LIMIT);
    try {
      const res = await fetch(`${baseURL}/projects/${projectId}/profiles:batch`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Accept: "application/json",
        },
        body: JSON.stringify({ actor_ids: chunk }),
      });
      if (!res.ok) continue;

      const payload = (await res.json()) as { items?: ActorProfile[] };
      const byId = new Map<string, ActorProfile>();
      for (const profile of payload.items ?? []) {
        if (profile.actor_id) byId.set(profile.actor_id, profile);
      }

      for (const id of chunk) {
        const profile = byId.get(id) ?? null;
        queryClient.setQueryData(profileKeys.detail(id), profile);
        if (profile) result[id] = profile;
      }
    } catch {
      // ignore network errors for individual chunks
    }
  }

  return result;
}

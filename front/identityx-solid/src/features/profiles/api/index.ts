import { batchGetPlatformProfiles } from "@trieoh/identityx-api";
import type { ActorProfile } from "@trieoh/identityx-api/schemas";

import { profileText } from "./fields";
import { profileKeys } from "./query-keys";

export { profileKeys };

export function profileDisplayName(
  profile?: ActorProfile | null,
): string | undefined {
  if (!profile) return undefined;
  if (profile.handle?.trim()) return "@" + profile.handle.trim();
  const raw = profile.profile?.display_name ?? profile.profile?.name;
  return profileText(raw) || undefined;
}

export function actorProfilesQueryOptions(actorIds: readonly string[]) {
  const unique = Array.from(new Set(actorIds.filter(Boolean))).sort();
  return {
    queryKey: profileKeys.batch(unique),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<Record<string, ActorProfile | null>> => {
      if (unique.length === 0) return {};
      const entries: Record<string, ActorProfile> = {};
      for (let start = 0; start < unique.length; start += 200) {
        const result = await batchGetPlatformProfiles(
          { actor_ids: unique.slice(start, start + 200) },
          { signal },
        );
        if (result.status === 200)
          for (const profile of result.data.items)
            entries[profile.actor_id] = profile;
      }
      return entries;
    },
    staleTime: 1000 * 60 * 10,
  };
}

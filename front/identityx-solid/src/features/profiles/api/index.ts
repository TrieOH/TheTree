import { batchGetPlatformProfiles } from "@trieoh/identityx-api";
import type { ActorProfile } from "@trieoh/identityx-api/schemas";

import { profileText } from "./fields";
import { profileKeys } from "./query-keys";

export { profileKeys };

export function profileDisplayName(
  profile?: ActorProfile | null,
): string | undefined {
  const handle = profile?.handle?.trim();
  const name = profile?.profile?.display_name ?? profile?.profile?.name;
  return handle ? "@" + handle : profileText(name) || undefined;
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
      const entries: Record<string, ActorProfile> = {};
      for (let start = 0; start < unique.length; start += 200) {
        const result = await batchGetPlatformProfiles(
          { actor_ids: unique.slice(start, start + 200) },
          { signal },
        );
        const profiles = result.status === 200 ? result.data.items : [];
        for (const profile of profiles) entries[profile.actor_id] = profile;
      }
      return entries;
    },
    staleTime: 1000 * 60 * 10,
  };
}

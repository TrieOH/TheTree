import { getPlatformProfile } from "@trieoh/identityx-api";
import type { ActorProfile } from "@trieoh/identityx-api/schemas";
import { appQueryClient } from "@/shared/lib/query-client";
import { profileKeys } from "./query-keys";

export { profileKeys };

export function profileDisplayName(
  profile?: ActorProfile | null,
): string | undefined {
  if (!profile) return undefined;
  const raw = profile.profile?.display_name ?? profile.profile?.name;
  if (typeof raw === "string" && raw.trim()) return raw.trim();
  if (profile.handle?.trim()) return profile.handle.trim();
  return undefined;
}

export function actorProfileQueryOptions(actorId: string) {
  return {
    queryKey: profileKeys.detail(actorId),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<ActorProfile | null> => {
      try {
        const result = await getPlatformProfile(actorId, { signal });
        return result.status === 200 ? result.data : null;
      } catch {
        return null;
      }
    },
    staleTime: 1000 * 60 * 10,
  };
}

export function actorProfilesQueryOptions(actorIds: readonly string[]) {
  const unique = Array.from(new Set(actorIds.filter(Boolean))).sort();
  return {
    queryKey: profileKeys.batch(unique),
    queryFn: async (): Promise<Record<string, ActorProfile | null>> => {
      if (unique.length === 0) return {};
      const entries = await Promise.all(
        unique.map(async (id) => {
          const profile = await appQueryClient.fetchQuery(
            actorProfileQueryOptions(id),
          );
          return [id, profile] as const;
        }),
      );
      return Object.fromEntries(entries);
    },
    staleTime: 1000 * 60 * 10,
  };
}

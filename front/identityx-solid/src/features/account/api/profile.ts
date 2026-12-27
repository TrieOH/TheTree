import { imageReference } from "@trieoh/front-core/storage/url";
import { useQuery } from "@trieoh/front-core-solid";
import { useAuth, type ProfileData } from "@trieoh/identityx-sdk-ts-solid";
import { appQueryClient } from "@/shared/lib/query-client";
import { profileKeys } from "@/features/profiles/api";

export interface AccountProfile {
  profile: ProfileData;
  handle?: string | null;
  pfp_url?: string | null;
  visibility?: "public" | "private";
}

export function useAccountProfile() {
  const { auth } = useAuth();
  const id = () => auth.profile()?.id;
  const queryKey = () => ["account", "profile", id()] as const;
  const query = useQuery(() => {
    const actorId = id();
    return {
      queryKey: queryKey(),
      enabled: !!actorId,
      queryFn: async (): Promise<AccountProfile> => {
        if (!actorId) throw new Error("Sign in to load your profile.");
        const result = await auth.getPlatformProfile(actorId);
        if (result.success) return result.data;
        if (result.code === 404) return { profile: {}, visibility: "private" };
        throw result;
      },
    };
  });
  function updated(data: AccountProfile) {
    const actorId = id();
    const previous = query().data;
    appQueryClient.setQueryData(queryKey(), data);
    void appQueryClient.invalidateQueries({
      queryKey: profileKeys.batches(),
      predicate: (entry) => entry.queryKey.includes(actorId),
    });
    for (const handle of new Set([previous?.handle, data.handle])) {
      if (handle)
        void appQueryClient.invalidateQueries({
          queryKey: profileKeys.publicProfile(false, handle),
        });
    }
  }
  async function setVisibility(visible: boolean) {
    const actorId = id();
    const current = query().data;
    if (!current || !actorId) throw new Error("Profile is unavailable.");
    const result = await auth.upsertPlatformProfile(actorId, {
      profile: current.profile,
      handle: current.handle,
      pfp_url: imageReference(current.pfp_url),
      visibility: visible ? "public" : "private",
    });
    if (!result.success) throw result;
    updated(result.data);
  }
  return { query, updated, setVisibility };
}

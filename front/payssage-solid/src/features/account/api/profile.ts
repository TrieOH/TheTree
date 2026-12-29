import { useQuery, useQueryClient } from "@trieoh/front-core-solid";
import { useEffectMutation } from "@trieoh/front-core-solid/effect-query";
import { uploadProfileImageEffect } from "@trieoh/front-core/storage/profile-upload";
import { imageReference } from "@trieoh/front-core/storage/url";
import { useAuth, type ProfileData } from "@trieoh/identityx-sdk-ts-solid";
import { Effect } from "effect";
import { accountKeys } from "@/shared/lib/query-keys";

interface AccountProfile {
  profile: ProfileData;
  handle?: string | null;
  pfp_url?: string | null;
  visibility?: "public" | "private";
}

export function useAccountProfile() {
  const { auth } = useAuth();
  const query = useQuery(() => {
    const id = auth.profile()?.id ?? "";
    return {
      queryKey: accountKeys.profile(id),
      enabled: Boolean(id),
      queryFn: async (): Promise<AccountProfile> => {
        const result = await auth.getProjectProfile(id);
        if (result.success) return result.data;
        // Nobody has one until the first change.
        if (result.code === 404) return { profile: {} };
        throw result;
      },
    };
  });
  const name = () => String(query().data?.profile.display_name ?? "");
  return { query, name };
}

export interface ProfileChange {
  /** With no name, the e-mail is shown. */
  name: string;
  /** A new photo, `null` to take away the one there is, or nothing to keep it. */
  photo?: File | null;
}
export function useSaveProfile(current: () => AccountProfile | undefined) {
  const { auth } = useAuth();
  const client = useQueryClient();
  const id = () => auth.profile()?.id ?? "";
  return useEffectMutation({
    mutationEffect: ({ name, photo }: ProfileChange) =>
      Effect.gen(function* () {
        const saved = current();
        // Without it, the rest of the profile would be lost.
        if (!saved) return yield* Effect.fail(new Error("Profile not loaded"));
        const { display_name: _, ...others } = saved.profile;
        const shown = name.trim();
        const sent =
          photo && (yield* uploadProfileImageEffect(photo, "pfpUrl"));
        const result = yield* Effect.tryPromise({
          try: () =>
            auth.upsertProjectProfile(id(), {
              profile: shown ? { ...others, display_name: shown } : others,
              handle: saved.handle,
              visibility: saved.visibility ?? "private",
              pfp_url: imageReference(
                sent === undefined ? saved.pfp_url : sent,
              ),
            }),
          catch: (cause) => cause,
        });
        return result.success ? result.data : yield* Effect.fail(result);
      }),
    onSuccess: (profile) =>
      client.setQueryData(accountKeys.profile(id()), profile),
  });
}

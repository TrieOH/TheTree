import type { JSX } from "@solidjs/web";
import { Show, createEffect, createMemo, type Accessor } from "solid-js";
import { useQuery, useQueryClient } from "@trieoh/front-core-solid";
import { userBadgesQueryOptions } from "@/features/badges/api";
import {
  type LoadProfile,
  profileKeys,
  profileQueryOptions,
} from "@/features/profile/api";
import {
  asUniventsProfile,
  profileDisplayName,
  type ActorProfile,
} from "../model/profile-data";
import { ProfileAboutSection } from "./ProfileAboutSection";
import { ProfileEmptyState } from "./ProfileEmptyState";
import { ProfileHeader } from "./ProfileHeader";
import { ProfileSkeleton } from "./ProfileSkeleton";
import { ProfileTabContent } from "./ProfileTabContent";
import { isProfileTabAvailable, type ProfileTab } from "../model/profile-tabs";
import { QueryBoundary } from "@/shared/ui/QueryBoundary";
import { classifyError } from "@/shared/lib/service-error";
import { prefetchQuery } from "@/shared/lib/route-data";

export interface ProfileViewProps {
  actorId: string;
  loadProfile?: LoadProfile;
  ownProfile?: boolean | Accessor<boolean>;
  viewerActorId?: string | Accessor<string | undefined>;
  activeTab: ProfileTab;
  onTabChange: (tab: ProfileTab) => void;
}

export function ProfileView(props: ProfileViewProps): JSX.Element {
  const query = useQuery(() =>
    props.loadProfile
      ? profileQueryOptions(props.actorId, props.loadProfile)
      : {
          queryKey: profileKeys.detail(props.actorId),
          queryFn: () => null,
        },
  );
  const data = createMemo<ActorProfile | undefined>(
    () => query().data ?? undefined,
  );
  const profile = createMemo(() =>
    asUniventsProfile({
      ...data()?.profile,
      ...(data()?.pfp_url !== undefined ? { pfpUrl: data()?.pfp_url } : {}),
    }),
  );
  const own = createMemo(() => {
    const isExplicitlyOwn =
      typeof props.ownProfile === "function"
        ? props.ownProfile()
        : props.ownProfile;
    const viewerActorId =
      typeof props.viewerActorId === "function"
        ? props.viewerActorId()
        : props.viewerActorId;

    return (
      Boolean(isExplicitlyOwn) ||
      Boolean(
        viewerActorId &&
        (data()?.actor_id === viewerActorId || props.actorId === viewerActorId),
      )
    );
  });
  // The URL can name an owner-only tab (a bookmark, or the session ending while
  // it is open). Without ownership it falls back to "about" instead of mounting
  // queries that need a session.
  const activeTab = createMemo<ProfileTab>(() =>
    isProfileTabAvailable(props.activeTab, own()) ? props.activeTab : "about",
  );
  // The badges tab is one click away and its data is a single cheap request:
  // have it in the cache before the click so the tab opens at once.
  const queryClient = useQueryClient();
  createEffect(
    () => data()?.actor_id,
    (actorId) => {
      if (actorId) void prefetchQuery(queryClient, userBadgesQueryOptions(actorId));
    },
  );
  const publicIdentifier = createMemo(
    () => data()?.handle ?? data()?.actor_id ?? props.actorId,
  );
  const participantName = createMemo(
    () => profile().legalName || profile().preferredName || "",
  );
  // A 404 is a definitive answer with its own wording; anything else gets the
  // panel's reason for the failure (offline, timeout, service down…).
  const errorMessage = (error: unknown) => {
    if (classifyError(error).kind !== "not-found") return undefined;
    return own()
      ? "Não encontramos os dados do seu usuário. Você ainda pode editar ou configurar o perfil."
      : "Não encontramos este perfil.";
  };

  return (
    <QueryBoundary
      query={query}
      what="este perfil"
      skeleton={<ProfileSkeleton ownProfile={own()} />}
      errorMessage={errorMessage}
      class="mx-auto my-8 max-w-xl"
    >
      {() => (
        <Show
          when={data()}
          fallback={
            <div class="mx-auto max-w-7xl px-4 py-8">
              <ProfileEmptyState message="Não encontramos os dados do seu usuário. Você ainda pode editar ou configurar o perfil." />
            </div>
          }
        >
          <div class="min-h-dvh bg-background pb-28">
            <ProfileHeader
              profile={profile()}
              name={profileDisplayName(profile())}
              profileUrl={`${typeof window !== "undefined" ? window.location.origin : ""}/profile/${data()?.handle ?? data()?.actor_id ?? ""}`}
              handle={data()?.handle ?? undefined}
              ownProfile={own()}
              activeTab={activeTab()}
              onTabChange={props.onTabChange}
            />
            <Show
              when={activeTab() === "about"}
              fallback={
                <ProfileTabContent
                  tab={activeTab() as Exclude<ProfileTab, "about">}
                  actorId={data()?.actor_id || props.actorId}
                  publicIdentifier={publicIdentifier()}
                  participantName={participantName()}
                  ownProfile={own()}
                />
              }
            >
              <ProfileAboutSection profile={profile()} ownProfile={own()} />
            </Show>
          </div>
        </Show>
      )}
    </QueryBoundary>
  );
}

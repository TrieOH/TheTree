import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import { workspaceLink } from "@/shared/lib/workspace-search";
import { Link } from "@tanstack/solid-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Avatar } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import ArrowLeft from "~icons/lucide/arrow-left";
import Shield from "~icons/lucide/shield-check";
import Eye from "~icons/lucide/eye";
import { TopBar } from "@/features/admin/shell/TopBar";
import { useAccountProfile } from "../api/profile";
import { Security } from "./Security";
import { Privacy } from "./Privacy";
export function AccountPage(props: { organizationId?: string }) {
  const { isInitializing, isAuthenticated } = useAuth();
  return (
    <main class="ix ix-admin min-h-svh bg-background font-body text-foreground">
      <TopBar
        organizationId={props.organizationId}
        parentId={props.organizationId}
        title="Security & privacy"
      />
      <Show when={!isInitializing()}>
        <Show
          when={isAuthenticated()}
          fallback={
            <Link
              class="mx-auto mt-20 block w-fit text-accent"
              to="/auth"
              search={{ redirect: "/account" }}
            >
              Sign in to manage your account
            </Link>
          }
        >
          <Preferences organizationId={props.organizationId} />
        </Show>
      </Show>
    </main>
  );
}
function Preferences(props: { organizationId?: string }) {
  const { auth } = useAuth();
  const { query: profile } = useAccountProfile();
  const [privacy, setPrivacy] = createSignal(location.hash === "#privacy");
  return (
    <div class="mx-auto grid max-w-5xl items-start gap-7 px-4 py-7 sm:px-7 md:grid-cols-[220px_minmax(0,1fr)] md:gap-12 md:py-12">
      <aside class="space-y-5 md:sticky md:top-23">
        <Link
          {...workspaceLink(props.organizationId)}
          class="touch-target inline-flex items-center gap-1.5 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground"
        >
          <ArrowLeft class="size-3.5" aria-hidden="true" />
          Back to workspace
        </Link>
        <div class="flex min-w-0 items-center gap-3">
          <Avatar
            src={resolveStorageUrl(profile().data?.pfp_url) || undefined}
            name={profile().data?.handle || auth.profile()?.email || "Account"}
            shape="pill"
            class="size-10 shrink-0 bg-accent/15 text-accent"
          />
          <div class="min-w-0">
            <p class="truncate font-heading font-semibold">
              {profile().data?.handle
                ? "@" + profile().data?.handle
                : "Account settings"}
            </p>
            <p
              class="truncate text-xs text-muted-foreground"
              title={auth.profile()?.email ?? ""}
            >
              {auth.profile()?.email}
            </p>
          </div>
        </div>
        <nav
          aria-label="Account settings"
          class="grid grid-cols-2 gap-1 rounded-lg border border-border bg-card p-1 md:grid-cols-1 md:border-none md:bg-transparent md:p-0"
        >
          <button
            class="ix-setting-tab"
            aria-pressed={privacy() ? "false" : "true"}
            onClick={() => setPrivacy(false)}
          >
            <Shield class="size-4" />
            Security
          </button>
          <button
            class="ix-setting-tab"
            aria-pressed={privacy() ? "true" : "false"}
            onClick={() => setPrivacy(true)}
          >
            <Eye class="size-4" />
            Privacy
          </button>
        </nav>
      </aside>
      <div class="ix-preferences min-w-0 space-y-5">
        <div class="pb-1">
          <h1 class="font-heading text-3xl font-semibold tracking-tight">
            {privacy() ? "Privacy" : "Security"}
          </h1>
          <p class="mt-1.5 text-sm text-muted-foreground">
            {privacy()
              ? "Control who sees your profile and manage your data."
              : "Manage how you sign in and which devices have access."}
          </p>
        </div>
        <Show when={privacy()} fallback={<Security />}>
          <Privacy />
        </Show>
      </div>
    </div>
  );
}

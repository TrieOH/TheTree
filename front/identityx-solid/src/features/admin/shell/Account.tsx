import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import { useAccountProfile } from "@/features/account/api/profile";
import { useQuery } from "@trieoh/front-core-solid";
import {
  organizationProjectsQueryOptions,
  organizationsQueryOptions,
} from "@/features/organizations/api";
import { projectsQueryOptions } from "@/features/projects/api";
import Search from "~icons/lucide/search";
import ChevronDown from "~icons/lucide/chevron-down";
import Building from "~icons/lucide/building-2";
import { Link } from "@tanstack/solid-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import {
  Avatar,
  Badge,
  Button,
  cn,
  Dialog,
  Popover,
  toast,
} from "@trieoh/ui-solid";
import { For, Show, createMemo, createSignal } from "solid-js";
import Globe from "~icons/lucide/globe";
import Settings from "~icons/lucide/settings";
import LogOut from "~icons/lucide/log-out";
import User from "~icons/lucide/user-round-pen";
import { appQueryClient } from "@/shared/lib/query-client";
import {
  profileDisplayLabel,
  ProfileEditorDialog,
} from "./ProfileEditorDialog";

const ROLE_VARIANTS = {
  owner: "accent",
  admin: "warning",
} as const;

function roleVariant(role?: string) {
  const key = role?.toLowerCase() as keyof typeof ROLE_VARIANTS;
  return ROLE_VARIANTS[key] ?? ("muted" as const);
}

export function Account(props: {
  organizationId?: string;
  organization?: string;
}) {
  const organizations = useQuery(() => organizationsQueryOptions());
  const [filter, setFilter] = createSignal("");
  const items = () => organizations().data ?? [];
  const searchable = createMemo(() =>
    items().map((org) => ({ org, text: normalize(org.name + " " + org.slug) })),
  );
  const matches = createMemo(() => {
    const term = normalize(filter().trim().replace(/^@/, ""));
    const list = searchable()
      .filter((entry) => entry.text.includes(term))
      .map((entry) => entry.org);
    const active = list.findIndex((org) => org.id === props.organizationId);
    if (active > 0) list.unshift(...list.splice(active, 1));
    return list;
  });
  const { auth } = useAuth();

  const [pending, setPending] = createSignal(false);
  const subject = () => auth.profile();
  const email = () => subject()?.email || "Account";

  const personalName = () => profileDisplayLabel(profile()) || email();
  const row =
    "flex min-h-12 items-center gap-3 rounded-lg px-2.5 transition-colors hover:bg-foreground/5 focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-accent";
  const activeRow = "bg-accent/12 text-accent hover:bg-accent/15";
  const personalAvatar = () => (
    <Avatar
      name={personalName().replace(/^@/, "")}
      src={resolveStorageUrl(profile()?.pfp_url) || undefined}
      shape="pill"
      class="size-8 shrink-0 overflow-hidden rounded-full border-border bg-accent/15 text-accent"
    />
  );

  async function logout() {
    setPending(true);
    try {
      const result = await auth.logout();
      if (!result.success) throw new Error();
      appQueryClient.clear();
      window.location.replace("/");
    } catch {
      toast.error("Could not sign out. Please try again.");
      setPending(false);
    }
  }

  const [editing, setEditing] = createSignal(false);
  const { query, updated } = useAccountProfile();
  const profile = () => query().data;
  const load = () => void query().refetch();

  return (
    <>
      <Popover
        ariaLabel="Account"
        align="end"
        width={328}
        onOpenChange={(open) => {
          if (!open) setFilter("");
        }}
        class="max-h-[75dvh] overflow-y-auto p-2 font-body text-sm"
        trigger={(trigger) => {
          const orgName = () =>
            props.organization ||
            items().find((org) => org.id === props.organizationId)?.name ||
            "Organization";
          const label = () =>
            props.organizationId ? `Org. ${orgName()}` : "Personal";
          return (
            <button
              {...trigger}
              aria-label="Account menu"
              title={props.organizationId ? orgName() : personalName()}
              class="group flex h-10 shrink-0 items-center gap-1.5 rounded-full pl-1.5 pr-2.5 transition-colors hover:bg-foreground/5 aria-expanded:bg-foreground/10 focus-visible:ring-2 focus-visible:ring-accent"
            >
              <Show when={props.organizationId} fallback={personalAvatar()}>
                <OrganizationAvatar
                  src={
                    items().find((org) => org.id === props.organizationId)
                      ?.pfp_url
                  }
                  name={orgName()}
                />
              </Show>
              <span class="hidden w-24 truncate text-left text-xs font-medium sm:block">
                {label()}
              </span>
              <ChevronDown class="size-3.5 shrink-0 text-muted-foreground transition-transform group-aria-expanded:rotate-180" />
            </button>
          );
        }}
      >
        {(close) => (
          <>
            <nav
              aria-label="Switch profile"
              class="mb-1 border-b border-border pb-1"
            >
              <p class="px-3 py-2 text-xs font-semibold text-muted-foreground">
                Switch profile
              </p>
              <Link
                to="/admin/projects"
                onClick={close}
                onMouseEnter={() =>
                  void appQueryClient
                    .query(projectsQueryOptions())
                    .catch(() => {})
                }
                onFocus={() =>
                  void appQueryClient
                    .query(projectsQueryOptions())
                    .catch(() => {})
                }
                class={cn(row, !props.organizationId && activeRow)}
                aria-current={!props.organizationId ? "true" : undefined}
                activeOptions={{ exact: true }}
              >
                {personalAvatar()}
                <span class="min-w-0 flex-1">
                  <span class="block truncate font-semibold">
                    {profileDisplayLabel(profile()) || "Personal"}
                  </span>
                  <span class="block truncate text-xs text-muted-foreground">
                    {email()}
                  </span>
                </span>
                <Show when={!props.organizationId}>
                  <span class="sr-only">Current workspace</span>
                </Show>
              </Link>
              <Show when={items().length}>
                <div class="mx-2.5 mt-2 flex items-center justify-between border-t border-border pt-3 pb-2 text-xs font-semibold text-muted-foreground">
                  Organizations
                  <span class="rounded-md bg-foreground/5 px-1.5 tabular-nums">
                    {items().length}
                  </span>
                </div>
                <Show when={items().length > 5}>
                  <label class="mx-1 mb-2 flex items-center gap-2 rounded-lg border border-border bg-foreground/5 px-2.5 focus-within:border-accent">
                    <Search class="size-4 shrink-0 text-muted-foreground" />
                    <input
                      type="search"
                      aria-label="Search organizations"
                      placeholder="Search by name or @slug"
                      class="h-9 min-w-0 flex-1 bg-transparent text-base outline-none sm:text-sm"
                      value={filter()}
                      onInput={(event) => setFilter(event.currentTarget.value)}
                    />
                  </label>
                </Show>
              </Show>
              <div class="max-h-[min(15rem,30dvh)] overflow-y-auto overscroll-contain">
                <Show when={items().length && !matches().length}>
                  <p
                    role="status"
                    class="px-3 py-4 text-center text-muted-foreground"
                  >
                    No organizations found
                  </p>
                </Show>
                <Show when={organizations().isPending}>
                  <p role="status" class="p-3">
                    Loading organizations…
                  </p>
                </Show>
                <Show when={organizations().isError}>
                  <p role="alert" class="p-3">
                    Could not load organizations.
                  </p>
                </Show>
                <For each={matches()}>
                  {(org) => {
                    const prefetchOrg = () => {
                      void appQueryClient
                        .query(organizationProjectsQueryOptions(org.id))
                        .catch(() => {});
                    };
                    return (
                      <Link
                        to="/admin/$organizationID"
                        params={{ organizationID: org.id }}
                        onClick={close}
                        onMouseEnter={prefetchOrg}
                        onFocus={prefetchOrg}
                        class={cn(
                          row,
                          props.organizationId === org.id && activeRow,
                        )}
                        aria-current={
                          props.organizationId === org.id ? "true" : undefined
                        }
                      >
                        <OrganizationAvatar src={org.pfp_url} name={org.name} />
                        <span class="min-w-0 flex-1" title={org.name}>
                          <span class="block truncate font-medium">
                            {org.name}
                          </span>
                          <span class="block truncate text-xs text-muted-foreground">
                            @{org.slug}
                          </span>
                        </span>
                        <Show when={org.role}>
                          {(role) => (
                            <Badge
                              variant={roleVariant(role())}
                              shape="soft"
                              class="shrink-0 capitalize"
                            >
                              {role()}
                            </Badge>
                          )}
                        </Show>
                      </Link>
                    );
                  }}
                </For>
              </div>
              <Link
                to="/admin"
                onClick={close}
                activeOptions={{ exact: true }}
                class="flex min-h-10 items-center gap-2 rounded-lg px-4 font-medium hover:bg-foreground/5"
              >
                <Building class="size-4" /> Manage organizations
              </Link>
            </nav>
            <Show when={subject()}>
              <Button
                variant="ghost"
                class="w-full justify-start"
                onClick={() => {
                  close();
                  setEditing(true);
                }}
              >
                <User class="size-4" />
                Edit profile
              </Button>
              <Show
                when={profile()?.visibility === "public" && profile()?.handle}
              >
                {(handle) => (
                  <Link
                    to="/user/$handle"
                    params={{ handle: handle() }}
                    onClick={close}
                    class="flex min-h-10 items-center gap-2 rounded-lg px-4 font-medium hover:bg-foreground/5"
                  >
                    <Globe class="size-4" />
                    Public profile
                  </Link>
                )}
              </Show>
              <Link
                to="/account"
                search={{ org: props.organizationId }}
                onClick={close}
                class="flex min-h-10 items-center gap-2 rounded-lg px-4 font-medium hover:bg-foreground/5"
              >
                <Settings class="size-4" />
                Security & privacy
              </Link>
            </Show>
            <Button
              variant="ghost"
              class="w-full justify-start"
              disabled={pending()}
              onClick={logout}
            >
              <LogOut class="size-4" />
              Sign out
            </Button>
          </>
        )}
      </Popover>
      <Show when={editing() && subject()} keyed>
        {(actor) => (
          <Show
            when={profile()}
            keyed
            fallback={
              <Dialog
                open
                title="Edit profile"
                onOpenChange={(open) => setEditing(open)}
              >
                <Show
                  when={query().isError}
                  fallback={<p role="status">Loading profile…</p>}
                >
                  <p role="alert" class="mb-3">
                    Could not load your profile.
                  </p>
                  <Button onClick={load}>Try again</Button>
                </Show>
              </Dialog>
            }
          >
            {(data) => (
              <ProfileEditorDialog
                data={data}
                actorId={actor.id}
                close={() => setEditing(false)}
                saved={updated}
              />
            )}
          </Show>
        )}
      </Show>
    </>
  );
}

function OrganizationAvatar(props: { name: string; src?: string | null }) {
  return (
    <Avatar
      name={props.name}
      src={resolveStorageUrl(props.src) || undefined}
      shape="pill"
      class="size-8 shrink-0 overflow-hidden rounded-full border-border bg-accent/15 text-accent"
    />
  );
}

function normalize(value: string) {
  return value.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
}

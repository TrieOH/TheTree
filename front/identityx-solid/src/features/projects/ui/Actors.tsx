import { Link } from "@tanstack/solid-router";
import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import type { Actor, ActorProfile } from "@trieoh/identityx-api/schemas";
import { Avatar, Button, Combobox, CopyButton, Popover, cn } from "@trieoh/ui-solid";
import { createSignal, createMemo, Show } from "solid-js";

import Ban from "~icons/lucide/ban";
import More from "~icons/lucide/ellipsis";
import Key from "~icons/lucide/key-round";
import Lock from "~icons/lucide/lock";
import Box from "~icons/lucide/box";
import { Logo } from "@/features/home/Brand";
import { serviceIcon } from "@/features/home/PreviewUI";

import { formatShortDate as date } from "@trieoh/shared-utils";
import { Records } from "@/features/admin/shell/Records";
import { actorName } from "../model/actor";

const methods: Record<string, string> = {
  password: "Password",
  api_key: "API key",
  github: "GitHub",
  github_auth: "GitHub",
  google: "Google",
  google_auth: "Google",
};

function formatMethod(method: string) {
  return methods[method] ?? method;
}

const methodIcons: Record<string, () => unknown> = {
  "API key": () => <Key class="size-4" />,
  Password: () => <Lock class="size-4" />,
  GitHub: () => <Logo name="GitHub" size={16} />,
  Google: () => <Logo name="Google" size={16} />,
};

function MethodIcon(props: { method: string }) {
  return <>{methodIcons[props.method]?.()}</>;
}

export function Actors(props: {
  projectId: string;
  onCreate?: () => void;
  items: Actor[];
  profiles?: Record<string, ActorProfile>;
}) {
  const [type, setType] = createSignal("");
  const displayName = (actor: Actor) =>
    actorName(actor, props.profiles?.[actor.id]);
  const avatarUrl = (actor: Actor) =>
    resolveStorageUrl(props.profiles?.[actor.id]?.pfp_url) || undefined;
  const items = createMemo(() =>
    type() ? props.items.filter((actor) => actor.type === type()) : props.items,
  );
  return (
    <Records
      createAction={
        props.onCreate
          ? { label: "New actor", onClick: props.onCreate }
          : undefined
      }
      title="Actors"
      tableClass="max-[681px]:[&_:is(td,th):is(:nth-child(2),:nth-child(4))]:hidden"
      data={items()}
      filterKey={type()}
      filterFields={[displayName, "email", "id"]}
      sortFields={[
        {
          key: "id",
          label: "Name",
          comparator: (a, b) => displayName(a).localeCompare(displayName(b)),
          ascLabel: "A to Z",
          descLabel: "Z to A",
        },
        { key: "type", label: "Type" },
        { key: "auth_method", label: "Auth method" },
        {
          key: "created_at",
          label: "Created",
          ascLabel: "Oldest first",
          descLabel: "Newest first",
        },
      ]}
      actions={
        props.items.length > 0 && (
          <Combobox
            aria-label="Filter by actor type"
            placeholder="All actors"
            searchable={false}
            class="w-36 max-sm:flex-1"
            shape="soft"
            options={[
              { value: "", label: "All actors" },
              { value: "human", label: "Human" },
              { value: "service", label: "Service" },
              { value: "machine", label: "Machine" },
            ]}
            value={type()}
            onChange={setType}
          />
        )
      }
      columns={[
        {
          id: "name",
          header: "Name",
          cell: (actor) => (
            <div class="flex items-center gap-2.5 font-medium">
              <Show
                when={actor.type === "human"}
                fallback={
                  <span class={cn(serviceIcon, "shrink-0 rounded-md")}>
                    <Box class="size-4" />
                  </span>
                }
              >
                <Avatar
                  src={avatarUrl(actor)}
                  name={displayName(actor)}
                  class={cn(
                    "size-8 rounded-full border-none",
                    actor.id.charCodeAt(0) % 2
                      ? "bg-accent/15 text-accent"
                      : "bg-blue-400/20 text-blue-200 light:text-blue-900",
                  )}
                />
              </Show>
              <span class="max-w-[24vw] truncate" title={displayName(actor)}>
                {displayName(actor)}
              </span>
            </div>
          ),
        },
        {
          id: "type",
          header: "Type",
          class: "capitalize",
          cell: (actor) => actor.type,
        },
        {
          id: "method",
          header: "Auth method",
          cell: (actor) => {
            const method = formatMethod(actor.auth_method);
            return (
              <div class="flex items-center gap-2 whitespace-nowrap">
                <MethodIcon method={method} />
                {method}
              </div>
            );
          },
        },
        {
          id: "created",
          header: "Created",
          class: "text-muted-foreground",
          cell: (actor) => date(actor.created_at),
        },
        {
          id: "details",
          header: <span class="sr-only">Details</span>,
          align: "right",
          class: "w-12",
          cell: (actor) => (
            <Popover
              ariaLabel="Actor details"
              align="end"
              class="space-y-2 break-all p-4 font-body text-sm"
              trigger={(trigger) => (
                <Button
                  {...trigger}
                  variant="ghost"
                  size="icon"
                  class="text-muted-foreground aria-expanded:bg-muted"
                  aria-label={"Details for " + displayName(actor)}
                >
                  <More class="size-4" />
                </Button>
              )}
            >
              <strong>{displayName(actor)}</strong>
              {actor.email && actor.email !== displayName(actor) && (
                <p class="text-muted-foreground">{actor.email}</p>
              )}
              <div class="flex items-center gap-2 font-mono text-xs text-muted-foreground">
                {actor.id}
                <CopyButton
                  text={actor.id}
                  label="Copy actor ID"
                  copiedLabel="Copied"
                />
              </div>
              <p class="capitalize">
                {actor.type} · {formatMethod(actor.auth_method)}
              </p>
              <p>Created {date(actor.created_at)}</p>
              <Show when={actor.type === "human"}>
                <Link
                  to="/admin/projects/$projectID/settings"
                  params={{ projectID: props.projectId }}
                  search={(previous) => ({
                    ...previous,
                    tab: "bans" as const,
                    user: actor.id,
                  })}
                  class="inline-flex h-8 items-center gap-1.5 rounded-md border border-border px-2.5 text-xs font-medium text-destructive transition-colors hover:bg-destructive/10 pointer-coarse:h-10"
                >
                  <Ban class="size-3.5" aria-hidden="true" />
                  Ban user…
                </Link>
              </Show>
            </Popover>
          ),
        },
      ]}
    />
  );
}

import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import CheckCircle2 from "~icons/lucide/check-circle-2";
import { formatTimestamp } from "@/features/domains/model";
import { projectActorsQueryOptions } from "@/features/projects/api";
import { useQuery } from "@trieoh/front-core-solid";
import type { ActorProfile } from "@trieoh/identityx-api/schemas";
import { Avatar, Badge, CopyButton } from "@trieoh/ui-solid";
import { createMemo, For, Show } from "solid-js";

export function OutdatedProfiles(props: {
  projectId: string;
  profiles: ActorProfile[];
  version: number;
}) {
  const actorsQuery = useQuery(() => ({
    ...projectActorsQueryOptions(props.projectId),
    enabled: props.profiles.length > 0,
  }));
  const actorById = createMemo(() => {
    const map = new Map<string, { email?: string | null; name?: string }>();
    for (const actor of actorsQuery().data ?? []) {
      const metaName =
        typeof actor.metadata?.name === "string" && actor.metadata.name.trim()
          ? actor.metadata.name.trim()
          : undefined;
      map.set(actor.id, { email: actor.email, name: metaName });
    }
    return map;
  });
  return (
    <div class="overflow-hidden rounded-xl border border-border bg-card">
      <Show
        when={props.profiles.length > 0}
        fallback={
          <div class="flex flex-col items-center gap-2 p-8 text-center">
            <CheckCircle2 class="size-6 text-success" aria-hidden="true" />
            <p class="text-sm font-medium text-foreground">
              All actor profiles are up to date
            </p>
            <p class="text-xs text-muted-foreground">
              No actors are behind schema v{props.version}.
            </p>
          </div>
        }
      >
        <div class="hidden grid-cols-[minmax(0,1.4fr)_180px_170px_96px] gap-4 border-b border-border bg-background/40 px-5 py-2 text-xs font-medium uppercase tracking-wider text-muted-foreground sm:grid">
          <span>Actor</span>
          <span>Actor ID</span>
          <span>Updated</span>
          <span class="text-right">Version</span>
        </div>
        <div class="divide-y divide-border text-xs">
          <For each={props.profiles}>
            {(profile) => {
              const actor = () => actorById().get(profile.actor_id);
              const label = () =>
                profile.handle?.trim() ||
                actor()?.name ||
                actor()?.email ||
                profile.actor_id;
              return (
                <div class="grid grid-cols-1 gap-2 px-4 py-3 sm:grid-cols-[minmax(0,1.4fr)_180px_170px_96px] sm:items-center sm:gap-4 sm:px-5">
                  <div class="flex min-w-0 items-center justify-between gap-3">
                    <div class="flex min-w-0 items-center gap-3">
                      <Avatar
                        src={resolveStorageUrl(profile.pfp_url) || undefined}
                        name={label()}
                        class="size-8 shrink-0 rounded-full border-none bg-accent/15 text-accent"
                      />
                      <div class="min-w-0">
                        <p class="truncate text-sm font-medium text-foreground">
                          {label()}
                        </p>
                        <Show
                          when={actor()?.email && actor()?.email !== label()}
                        >
                          <p class="truncate text-xs text-muted-foreground">
                            {actor()?.email}
                          </p>
                        </Show>
                      </div>
                    </div>
                    <Badge variant="warning" class="sm:hidden">
                      v{profile.schema_version} → v{props.version}
                    </Badge>
                  </div>

                  <div class="flex items-center gap-1 pl-11 font-mono text-xs text-muted-foreground sm:pl-0">
                    <span>
                      {profile.actor_id.slice(0, 8)}…
                      {profile.actor_id.slice(-4)}
                    </span>
                    <CopyButton
                      text={profile.actor_id}
                      label="Copy actor ID"
                      copiedLabel="Copied"
                    />
                  </div>

                  <span class="pl-11 text-xs text-muted-foreground sm:pl-0">
                    {formatTimestamp(profile.updated_at)}
                  </span>

                  <div class="hidden justify-end sm:flex">
                    <Badge variant="warning">
                      v{profile.schema_version} → v{props.version}
                    </Badge>
                  </div>
                </div>
              );
            }}
          </For>
        </div>
      </Show>
    </div>
  );
}

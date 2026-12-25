import { useQuery } from "@trieoh/front-core-solid";
import type { Ban } from "@trieoh/identityx-api/schemas";
import { Avatar, Button, CopyButton, EmptyState, InputLabel, Skeleton, toast } from "@trieoh/ui-solid";
import { createMemo, createSignal, For, Show, untrack } from "solid-js";
import BanIcon from "~icons/lucide/ban";
import Undo2 from "~icons/lucide/undo-2";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { httpMessage } from "@/features/admin/shell/errors";
import { LoadError } from "@/features/admin/shell/LoadError";
import { formatTimestamp } from "@/features/domains/model";
import { PersonSelect } from "@/features/profiles/ui/PersonSelect";
import { projectBansQueryOptions } from "../api";
import { useProjectUsers } from "../api/people";
import { banProjectActor, unbanProjectActor } from "../api/mutations";

export function ProjectBansSection(props: {
  projectId: string;
  /** Already chosen when the section opens. */
  userId?: string;
}) {
  const [actorId, setActorId] = createSignal(
    untrack(() => props.userId ?? ""),
  );
  const [reason, setReason] = createSignal("");
  const [busy, setBusy] = createSignal(false);

  const bansQuery = useQuery(() => projectBansQueryOptions(props.projectId));
  const users = useProjectUsers(() => props.projectId);
  const candidates = createMemo(() => {
    const banned = new Set(bansQuery().data?.map((ban) => ban.actor_id));
    return users.people().filter((person) => !banned.has(person.id));
  });

  async function handleBan(e: SubmitEvent) {
    e.preventDefault();
    if (busy()) return;
    if (!candidates().some((person) => person.id === actorId())) {
      toast.error("Choose who to ban.");
      return;
    }
    if (!reason().trim()) return;
    setBusy(true);
    try {
      await banProjectActor(
        props.projectId,
        actorId(),
        reason().trim(),
      );
      setActorId("");
      setReason("");
      toast.success("User banned. They were notified by email.");
    } catch (err) {
      toast.error(httpMessage(err) ?? "Could not ban user.");
    } finally {
      setBusy(false);
    }
  }

  async function handleUnban(targetActorId: string) {
    if (busy()) return;
    setBusy(true);
    try {
      await unbanProjectActor(props.projectId, targetActorId);
      toast.success("User unbanned.");
    } catch (err) {
      toast.error(httpMessage(err) ?? "Could not unban user.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div class="flex flex-col gap-5">
      <form
        onSubmit={handleBan}
        aria-label="Ban a user"
        class="overflow-hidden rounded-2xl border border-border bg-card text-sm"
      >
        <div class="border-b border-border px-4 py-4 sm:px-5">
          <h2 class="font-heading text-sm font-semibold tracking-tight text-foreground">
            Ban a user
          </h2>
          <p class="mt-0.5 text-xs text-muted-foreground">
            Blocks someone who signed up to this project. Project members are
            IdentityX accounts and can only be banned by platform admins.
          </p>
        </div>
        <div class="grid gap-4 p-4 sm:grid-cols-2 sm:p-5">
          <Show
            when={!users.query().isError || users.query().data}
            fallback={
              <LoadError
                variant="row"
                class="rounded-md border border-border bg-muted/40"
                what="this project's users"
                error={users.query().error}
                onRetry={() => void users.query().refetch()}
              />
            }
          >
            <PersonSelect
              caption="User"
              placeholder="Choose who to ban"
              people={candidates()}
              value={actorId()}
              onChange={setActorId}
              loading={users.query().isPending}
              emptyMessage="No user of this project matches."
            />
          </Show>
          <InputLabel
            {...accessInput}
            name="ban_reason"
            label="Reason (sent by email)"
            value={reason()}
            onInput={(e) => setReason(e.currentTarget.value)}
            required
          />
        </div>
        <div class="flex items-center justify-end border-t border-border px-4 py-3 sm:px-5">
          <Button
            type="submit"
            variant="destructive"
            disabled={busy() || !users.query().data}
          >
            <BanIcon class="size-3.5" aria-hidden="true" />
            Ban user
          </Button>
        </div>
      </form>

      <section class="overflow-hidden rounded-2xl border border-border bg-card text-sm">
        <div class="flex items-center gap-2 border-b border-border px-4 py-4 sm:px-5">
          <h2 class="font-heading text-sm font-semibold tracking-tight text-foreground">
            Banned users
          </h2>
          <Show when={bansQuery().data?.length}>
            {(count) => (
              <span class="rounded bg-muted px-1.5 py-0.5 text-xs text-muted-foreground tabular-nums">
                {count()}
              </span>
            )}
          </Show>
        </div>
        <Show
          when={!bansQuery().isPending}
          fallback={
            <div class="space-y-3 p-4 sm:p-5">
              <Skeleton class="h-10 w-full" />
              <Skeleton class="h-10 w-full" />
            </div>
          }
        >
          <Show
            when={(bansQuery().data?.length ?? 0) > 0}
            fallback={
              <Show
                when={bansQuery().isError}
                fallback={
                  <EmptyState
                    variant="plain"
                    glow={false}
                    class="[&_h3]:font-heading [&_h3]:text-sm [&_p]:text-xs"
                    title="No banned users"
                    description="People you ban from this project will appear here."
                  />
                }
              >
                <LoadError
                  variant="plain"
                  what="banned users"
                  error={bansQuery().error}
                  onRetry={() => void bansQuery().refetch()}
                />
              </Show>
            }
          >
            <ul class="divide-y divide-border">
              <For each={bansQuery().data ?? []}>
                {(ban) => (
                  <BanRow
                    ban={ban}
                    busy={busy()}
                    onUnban={(id) => void handleUnban(id)}
                  />
                )}
              </For>
            </ul>
          </Show>
        </Show>
      </section>
    </div>
  );
}

function BanRow(props: {
  ban: Ban;
  busy: boolean;
  onUnban: (actorId: string) => void;
}) {
  return (
    <li class="flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-5">
      <div class="flex min-w-0 flex-1 items-start gap-3">
        <Avatar
          name={props.ban.email ?? "Deleted account"}
          class="size-8 shrink-0 rounded-full border-none bg-destructive/15 text-destructive"
        />
        <div class="min-w-0 space-y-0.5">
          <p class="truncate text-sm font-medium text-foreground">
            {props.ban.email ?? "Deleted account"}
          </p>
          <p class="text-xs text-foreground/80">{props.ban.reason}</p>
          <div class="flex flex-wrap items-center gap-x-1.5 text-xs text-muted-foreground">
            <span>Banned {formatTimestamp(props.ban.banned_at)}</span>
            <Show when={props.ban.actor_id}>
              {(id) => (
                <span class="inline-flex min-w-0 items-center gap-1">
                  <span aria-hidden="true">·</span>
                  <span class="truncate font-mono" title={id()}>
                    {id().slice(0, 8)}…{id().slice(-4)}
                  </span>
                  <CopyButton
                    size="sm"
                    class="size-5"
                    text={id()}
                    label="Copy actor ID"
                    copiedLabel="Copied"
                  />
                </span>
              )}
            </Show>
          </div>
        </div>
      </div>
      <Show when={props.ban.actor_id}>
        {(id) => (
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={props.busy}
            onClick={() => props.onUnban(id())}
          >
            <Undo2 class="size-3.5" aria-hidden="true" />
            Unban
          </Button>
        )}
      </Show>
    </li>
  );
}

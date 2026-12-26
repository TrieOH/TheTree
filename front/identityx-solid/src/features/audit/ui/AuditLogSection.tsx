import { useQuery } from "@trieoh/front-core-solid";
import type { AuditAction, AuditEntry } from "@trieoh/identityx-api/schemas";
import { Badge, Button, Combobox, EmptyState, Skeleton, cn } from "@trieoh/ui-solid";
import { createSignal, For, Show } from "solid-js";
import Check from "~icons/lucide/check";
import ChevronLeft from "~icons/lucide/chevron-left";
import ChevronRight from "~icons/lucide/chevron-right";
import X from "~icons/lucide/x";
import { LoadError } from "@/features/admin/shell/LoadError";
import { formatTimestamp } from "@/features/domains/model";
import { auditActionLabel, auditActionOptions, clientLabel } from "../model";

export interface AuditLogPageResult {
  items: AuditEntry[];
  next_cursor?: string | null;
}

const columns =
  "sm:grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)_10rem] sm:items-center sm:gap-4";

export function AuditLogSection(props: {
  title?: string;
  description?: string;
  queryKey: readonly unknown[];
  fetcher: (params: {
    action?: AuditAction;
    cursor?: string;
  }) => Promise<AuditLogPageResult>;
}) {
  const [action, setAction] = createSignal("");
  // The cursor of every page opened so far; the last one is on screen.
  const [cursors, setCursors] = createSignal<string[]>([]);
  const cursor = () => cursors().at(-1);

  const query = useQuery(() => ({
    queryKey: [...props.queryKey, action(), cursor()] as const,
    queryFn: () =>
      props.fetcher({
        action: (action() || undefined) as AuditAction | undefined,
        cursor: cursor(),
      }),
  }));

  return (
    <section class="overflow-hidden rounded-2xl border border-border bg-card text-sm">
      <div class="flex flex-wrap items-center justify-between gap-3 border-b border-border px-4 py-4 sm:px-5">
        <div class="min-w-0">
          <h2 class="font-heading text-sm font-semibold tracking-tight text-foreground">
            {props.title ?? "Audit log"}
          </h2>
          <p class="mt-0.5 text-xs text-muted-foreground">
            {props.description ?? "Security and administrative events."}
          </p>
        </div>
        <Combobox
          aria-label="Filter by event"
          placeholder="All events"
          searchPlaceholder="Search events"
          class="w-full sm:w-56"
          options={auditActionOptions}
          value={action()}
          onChange={(next) => {
            setAction(next ?? "");
            setCursors([]);
          }}
        />
      </div>

      <Show
        when={!query().isPending}
        fallback={
          <div class="space-y-3 p-4 sm:p-5">
            <Skeleton class="h-9 w-full" />
            <Skeleton class="h-9 w-full" />
            <Skeleton class="h-9 w-full" />
          </div>
        }
      >
        <Show
          when={!query().isError}
          fallback={
            <LoadError
              variant="plain"
              what="events"
              error={query().error}
              onRetry={() => void query().refetch()}
            />
          }
        >
          <Show
            when={(query().data?.items.length ?? 0) > 0}
            fallback={
              <EmptyState
                variant="plain"
                glow={false}
                class="[&_h3]:font-heading [&_h3]:text-sm [&_p]:text-xs"
                title={action() ? "No matching events" : "No events yet"}
                description={
                  action()
                    ? "Choose another event or show all of them."
                    : "New activity will appear here."
                }
              />
            }
          >
            <div
              class={cn(
                "hidden border-b border-border bg-background/40 px-5 py-2 text-xs font-medium tracking-wider text-muted-foreground uppercase sm:grid",
                columns,
              )}
            >
              <span>Event</span>
              <span>Source</span>
              <span class="text-right">When</span>
            </div>
            <ul class="divide-y divide-border text-xs">
              <For each={query().data?.items ?? []}>
                {(entry) => <AuditRow entry={entry} />}
              </For>
            </ul>
          </Show>
        </Show>
      </Show>

      <Show when={cursors().length > 0 || query().data?.next_cursor}>
        <div class="flex items-center justify-between border-t border-border bg-background/30 px-3 py-2">
          <Button
            size="sm"
            variant="ghost"
            class="px-2 text-xs"
            disabled={cursors().length === 0}
            onClick={() => setCursors((pages) => pages.slice(0, -1))}
          >
            <ChevronLeft class="size-3.5" aria-hidden="true" />
            Previous
          </Button>
          <Button
            size="sm"
            variant="ghost"
            class="px-2 text-xs"
            disabled={!query().data?.next_cursor}
            onClick={() => {
              const next = query().data?.next_cursor;
              if (next) setCursors((pages) => [...pages, next]);
            }}
          >
            Next
            <ChevronRight class="size-3.5" aria-hidden="true" />
          </Button>
        </div>
      </Show>
    </section>
  );
}

function AuditRow(props: { entry: AuditEntry }) {
  const failed = () => props.entry.outcome === "failure";
  return (
    <li class={cn("grid gap-1 px-4 py-3 sm:px-5", columns)}>
      <div class="flex min-w-0 items-center gap-3">
        <span
          aria-hidden="true"
          class={cn(
            "grid size-7 shrink-0 place-items-center rounded-full",
            failed()
              ? "bg-destructive/15 text-destructive"
              : "bg-success/15 text-success",
          )}
        >
          <Show when={failed()} fallback={<Check class="size-3.5" />}>
            <X class="size-3.5" />
          </Show>
        </span>
        <span
          class="min-w-0 truncate text-sm font-medium text-foreground"
          title={props.entry.action}
        >
          {auditActionLabel(props.entry.action)}
        </span>
        <Show when={failed()}>
          <Badge
            variant="destructive"
            shape="soft"
            class="dark:text-destructive"
          >
            Failed
          </Badge>
        </Show>
      </div>
      <p class="min-w-0 truncate pl-10 text-muted-foreground sm:pl-0">
        <span class="font-mono">{props.entry.ip ?? "Unknown IP"}</span>
        <Show when={props.entry.user_agent}>
          {(agent) => <span title={agent()}> · {clientLabel(agent())}</span>}
        </Show>
      </p>
      <time
        datetime={props.entry.occurred_at}
        class="pl-10 text-muted-foreground tabular-nums sm:pl-0 sm:text-right"
      >
        {formatTimestamp(props.entry.occurred_at)}
      </time>
    </li>
  );
}

import { useQuery } from "@trieoh/front-core-solid";
import {
  acceptInvitation,
  declineInvitation,
  listMyNotifications,
  markAllNotificationsRead,
  markNotificationRead,
} from "@trieoh/identityx-api";
import { Badge, Button, cn, Popover, toast } from "@trieoh/ui-solid";
import { createSignal, For, Show } from "solid-js";
import Bell from "~icons/lucide/bell";
import Check from "~icons/lucide/check";
import CheckCheck from "~icons/lucide/check-check";
import ChevronLeft from "~icons/lucide/chevron-left";
import ChevronRight from "~icons/lucide/chevron-right";
import X from "~icons/lucide/x";
import { notificationKeys } from "@/features/admin/api/query-keys";
import { formatTimestamp } from "@/features/domains/model";
import { organizationKeys } from "@/features/organizations/api";
import { projectKeys } from "@/features/projects/api";
import { appQueryClient } from "@/shared/lib/query-client";
import { httpMessage } from "./errors";

export function Inbox() {
  const [offset, setOffset] = createSignal(0);
  const [busy, setBusy] = createSignal(false);

  const query = useQuery(() => ({
    queryKey: notificationKeys.page(offset()),
    queryFn: async () => {
      const r = await listMyNotifications({ offset: offset(), limit: 10 });
      if (r.status !== 200) throw r;
      return r.data;
    },
  }));

  async function run(action: () => Promise<unknown>) {
    if (busy()) return;
    setBusy(true);
    try {
      await action();
      await appQueryClient.invalidateQueries({ queryKey: notificationKeys.all });
    } catch (e) {
      toast.error(httpMessage(e) ?? "Could not update notifications.");
    } finally {
      setBusy(false);
    }
  }

  const count = () => query().data?.unread_count ?? 0;

  return (
    <Popover
      align="end"
      ariaLabel="Notifications"
      width={368}
      onOpenChange={(open) => {
        if (open) void query().refetch();
      }}
      class="overflow-hidden p-0 font-body text-sm"
      trigger={(trigger) => (
        <button
          {...trigger}
          aria-label={
            count() > 0 ? `Notifications (${count()} unread)` : "Notifications"
          }
          class="relative grid size-9 place-items-center rounded-full text-muted-foreground transition-colors hover:bg-foreground/5 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent"
        >
          <Bell class="size-4" aria-hidden="true" />
          <Show when={count() > 0}>
            <span class="absolute right-0.5 top-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-destructive px-1 text-[10px] font-semibold leading-none text-destructive-foreground ring-2 ring-card">
              {count() > 9 ? "9+" : count()}
            </span>
          </Show>
        </button>
      )}
    >
      <div class="flex flex-col">
        <div class="flex items-center justify-between border-b border-border px-4 py-2.5">
          <div class="flex items-center gap-2">
            <h2 class="font-heading text-sm font-semibold tracking-tight">
              Notifications
            </h2>
            <Show when={count() > 0}>
              <Badge variant="destructive">{count()}</Badge>
            </Show>
          </div>
          <Button
            variant="ghost"
            size="sm"
            class="h-7 px-2 text-xs"
            disabled={busy() || count() === 0}
            onClick={() => void run(() => markAllNotificationsRead())}
          >
            <CheckCheck class="size-3.5" aria-hidden="true" />
            Mark all read
          </Button>
        </div>

        <Show when={query().isError}>
          <p role="alert" class="p-4 text-xs text-destructive">
            Could not load notifications.
          </p>
        </Show>

        <Show when={query().data}>
          {(data) => (
            <>
              <div class="max-h-[min(24rem,60dvh)] divide-y divide-border overflow-y-auto">
                <For
                  each={data().items}
                  fallback={
                    <div class="flex flex-col items-center gap-1.5 px-4 py-8 text-center">
                      <Bell
                        class="size-5 text-muted-foreground/50"
                        aria-hidden="true"
                      />
                      <p class="text-xs text-muted-foreground">
                        You&apos;re all caught up.
                      </p>
                    </div>
                  }
                >
                  {(item) => {
                    const id = String(
                      item.payload.invitation_id ?? item.reference_id ?? "",
                    );
                    const isPendingInvite =
                      Boolean(id) &&
                      (item.kind === "org_invitation" ||
                        item.kind === "project_invitation") &&
                      item.payload.status === "pending";
                    const unread = !item.read_at;

                    return (
                      <article
                        class={cn(
                          "space-y-2 px-4 py-3 transition-colors",
                          unread && "bg-accent/5",
                        )}
                      >
                        <div class="flex items-start justify-between gap-2">
                          <div class="flex min-w-0 items-center gap-2">
                            <Show when={unread}>
                              <span
                                class="size-2 shrink-0 rounded-full bg-destructive"
                                aria-hidden="true"
                              />
                            </Show>
                            <p class="truncate text-xs font-semibold capitalize text-foreground">
                              {item.kind.replaceAll("_", " ")}
                            </p>
                          </div>
                          <span class="shrink-0 text-xs text-muted-foreground">
                            {formatTimestamp(item.created_at)}
                          </span>
                        </div>

                        <p class="text-xs text-muted-foreground">
                          {String(
                            item.payload.target_name ??
                              item.payload.message ??
                              "",
                          )}
                          <Show when={item.payload.role}>
                            {" · "}
                            <span class="capitalize text-foreground">
                              {String(item.payload.role)}
                            </span>
                          </Show>
                        </p>

                        <Show when={isPendingInvite || unread}>
                          <div class="flex flex-wrap items-center gap-1.5 pt-0.5">
                            <Show when={isPendingInvite}>
                              <Button
                                size="sm"
                                class="h-7 px-2.5 text-xs"
                                disabled={busy()}
                                onClick={() =>
                                  void run(async () => {
                                    await acceptInvitation(id);
                                    await Promise.all([
                                      appQueryClient.invalidateQueries({
                                        queryKey: organizationKeys.all,
                                      }),
                                      appQueryClient.invalidateQueries({
                                        queryKey: projectKeys.all,
                                      }),
                                    ]);
                                    toast.success("Invitation accepted.");
                                  })
                                }
                              >
                                <Check class="size-3" aria-hidden="true" />
                                Accept
                              </Button>
                              <Button
                                size="sm"
                                variant="outline"
                                class="h-7 px-2.5 text-xs"
                                disabled={busy()}
                                onClick={() =>
                                  void run(async () => {
                                    await declineInvitation(id);
                                    toast.success("Invitation declined.");
                                  })
                                }
                              >
                                <X class="size-3" aria-hidden="true" />
                                Decline
                              </Button>
                            </Show>
                            <Show when={unread}>
                              <Button
                                size="sm"
                                variant="ghost"
                                class="ml-auto h-7 px-2 text-xs text-muted-foreground"
                                disabled={busy()}
                                onClick={() =>
                                  void run(() => markNotificationRead(item.id))
                                }
                              >
                                Mark read
                              </Button>
                            </Show>
                          </div>
                        </Show>
                      </article>
                    );
                  }}
                </For>
              </div>

              <Show when={offset() > 0 || data().items.length === 10}>
                <div class="flex items-center justify-between border-t border-border bg-background/30 px-3 py-2">
                  <Button
                    size="sm"
                    variant="ghost"
                    class="h-7 px-2 text-xs"
                    disabled={offset() === 0}
                    onClick={() => setOffset((n) => Math.max(0, n - 10))}
                  >
                    <ChevronLeft class="size-3.5" aria-hidden="true" />
                    Previous
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    class="h-7 px-2 text-xs"
                    disabled={data().items.length < 10}
                    onClick={() => setOffset((n) => n + 10)}
                  >
                    Next
                    <ChevronRight class="size-3.5" aria-hidden="true" />
                  </Button>
                </div>
              </Show>
            </>
          )}
        </Show>
      </div>
    </Popover>
  );
}

import { useQuery } from "@trieoh/front-core-solid";
import { Button, Popover, Skeleton, toast } from "@trieoh/ui-solid";
import { createSignal, For, Show } from "solid-js";
import Bell from "~icons/lucide/bell";
import CheckCheck from "~icons/lucide/check-check";
import ChevronLeft from "~icons/lucide/chevron-left";
import ChevronRight from "~icons/lucide/chevron-right";
import {
  acceptInboxInvitation,
  acceptInboxTransfer,
  declineInboxInvitation,
  declineInboxTransfer,
  INBOX_PAGE_SIZE,
  markAllRead,
  markOneRead,
  notificationsPageQueryOptions,
} from "../api/notifications";
import { httpMessage } from "./errors";
import { LoadError } from "./LoadError";
import { NotificationItem } from "./NotificationItem";

export function Inbox() {
  const [offset, setOffset] = createSignal(0);
  const [busy, setBusy] = createSignal(false);

  const query = useQuery(() => notificationsPageQueryOptions(offset()));

  async function run(action: () => Promise<unknown>, successMessage?: string) {
    if (busy()) return;
    setBusy(true);
    try {
      await action();
      if (successMessage) toast.success(successMessage);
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
          class="relative grid size-9 place-items-center rounded-full text-muted-foreground pointer-coarse:size-11 transition-colors hover:bg-foreground/5 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent"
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
              <span class="rounded-md bg-accent/15 px-1.5 py-0.5 text-[11px] font-medium text-accent tabular-nums">
                {count()} new
              </span>
            </Show>
          </div>
          <Button
            variant="ghost"
            size="sm"
            class="px-2 text-xs"
            disabled={busy() || count() === 0}
            onClick={() => void run(markAllRead)}
          >
            <CheckCheck class="size-3.5" aria-hidden="true" />
            Mark all read
          </Button>
        </div>

        <Show when={query().isError}>
          <LoadError
            variant="row"
            what="notifications"
            error={query().error}
            onRetry={() => void query().refetch()}
          />
        </Show>

        <Show when={query().isPending}>
          <div class="space-y-3 p-4">
            <Skeleton class="h-10 w-full" />
            <Skeleton class="h-10 w-full" />
            <Skeleton class="h-10 w-full" />
          </div>
        </Show>

        <Show when={query().data}>
          {(data) => (
            <>
              <div class="max-h-[min(24rem,60dvh)] divide-y divide-border overflow-y-auto">
                <For
                  each={data().items}
                  fallback={
                    <div class="flex flex-col items-center gap-3 px-4 py-10 text-center">
                      <span class="grid size-10 place-items-center rounded-full bg-muted text-muted-foreground">
                        <Bell class="size-4.5" aria-hidden="true" />
                      </span>
                      <div class="space-y-0.5">
                        <p class="text-[13px] font-medium">
                          You&apos;re all caught up
                        </p>
                        <p class="text-xs text-muted-foreground">
                          Invitations and project alerts show up here.
                        </p>
                      </div>
                    </div>
                  }
                >
                  {(item) => (
                    <NotificationItem
                      item={item}
                      busy={busy()}
                      onAcceptInvite={(id) =>
                        void run(
                          () => acceptInboxInvitation(id),
                          "Invitation accepted.",
                        )
                      }
                      onDeclineInvite={(id) =>
                        void run(
                          () => declineInboxInvitation(id),
                          "Invitation declined.",
                        )
                      }
                      onAcceptTransfer={(id) =>
                        void run(
                          () => acceptInboxTransfer(id),
                          "Transfer accepted.",
                        )
                      }
                      onDeclineTransfer={(id) =>
                        void run(
                          () => declineInboxTransfer(id),
                          "Transfer declined.",
                        )
                      }
                      onMarkRead={(id) => void run(() => markOneRead(id))}
                    />
                  )}
                </For>
              </div>

              <Show
                when={offset() > 0 || data().items.length === INBOX_PAGE_SIZE}
              >
                <div class="flex items-center justify-between border-t border-border bg-background/30 px-3 py-2">
                  <Button
                    size="sm"
                    variant="ghost"
                    class="px-2 text-xs"
                    disabled={offset() === 0}
                    onClick={() =>
                      setOffset((n) => Math.max(0, n - INBOX_PAGE_SIZE))
                    }
                  >
                    <ChevronLeft class="size-3.5" aria-hidden="true" />
                    Previous
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    class="px-2 text-xs"
                    disabled={data().items.length < INBOX_PAGE_SIZE}
                    onClick={() => setOffset((n) => n + INBOX_PAGE_SIZE)}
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

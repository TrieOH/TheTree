import type { Notification } from "@trieoh/identityx-api/schemas";
import { useQuery } from "@trieoh/front-core-solid";
import { Button, NotificationInbox, toast } from "@trieoh/ui-solid";
import { createMemo, createSignal, Show } from "solid-js";
import { formatTimestamp } from "@/features/domains/model";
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
import {
  notificationIcon,
  notificationSummary,
  notificationTitle,
  pendingAnswer,
} from "./notification-text";

const labels = {
  title: "Notifications",
  unread: (count: number) => `Notifications (${count} unread)`,
  count: (count: number) => `${count} new`,
  markAll: "Mark all read",
  markOne: "Mark as read",
  emptyTitle: "You're all caught up",
  emptyDescription: "Invitations and project alerts show up here.",
  previous: "Previous",
  next: "Next",
};
const answers = {
  invitation: {
    what: "Invitation",
    accept: acceptInboxInvitation,
    decline: declineInboxInvitation,
  },
  transfer: {
    what: "Transfer",
    accept: acceptInboxTransfer,
    decline: declineInboxTransfer,
  },
};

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

  function Answer(props: { item: Notification }) {
    return (
      <Show when={pendingAnswer(props.item)}>
        {(pending) => {
          const answer = () => answers[pending().kind];
          return (
            <>
              <Button
                size="sm"
                class="h-7 px-3 text-xs"
                disabled={busy()}
                onClick={() =>
                  void run(
                    () => answer().accept(pending().id),
                    `${answer().what} accepted.`,
                  )
                }
              >
                Accept
              </Button>
              <Button
                size="sm"
                variant="outline"
                class="h-7 px-3 text-xs"
                disabled={busy()}
                onClick={() =>
                  void run(
                    () => answer().decline(pending().id),
                    `${answer().what} declined.`,
                  )
                }
              >
                Decline
              </Button>
            </>
          );
        }}
      </Show>
    );
  }

  // Apart from the query, whose every change would make all the rows again.
  const page = createMemo(() => query().data);
  const items = createMemo(() =>
    page()?.items.map((item) => ({
      id: item.id,
      icon: notificationIcon(item.kind),
      title: notificationTitle(item.kind),
      summary: notificationSummary(item),
      date: item.created_at,
      dateText: formatTimestamp(item.created_at) ?? "",
      unread: !item.read_at,
      actions: () => <Answer item={item} />,
    })),
  );

  return (
    <NotificationInbox
      class="font-body"
      labels={labels}
      items={items()}
      unreadCount={page()?.unread_count ?? 0}
      loading={query().isPending}
      error={query().isError}
      renderError={() => (
        <LoadError
          variant="row"
          what="notifications"
          error={query().error}
          onRetry={() => void query().refetch()}
        />
      )}
      onOpen={() => void query().refetch()}
      busy={busy()}
      onMarkRead={(id) => void run(() => markOneRead(id))}
      onMarkAllRead={() => void run(markAllRead)}
      onPrevious={
        offset() > 0
          ? () => setOffset((n) => Math.max(0, n - INBOX_PAGE_SIZE))
          : undefined
      }
      onNext={
        page()?.items.length === INBOX_PAGE_SIZE
          ? () => setOffset((n) => n + INBOX_PAGE_SIZE)
          : undefined
      }
    />
  );
}

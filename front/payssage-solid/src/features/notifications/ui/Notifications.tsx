import { Link } from "@tanstack/solid-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useQuery } from "@trieoh/front-core-solid";
import type {
  Notification,
  NotificationKind,
} from "@trieoh/payssage-api/schemas";
import {
  Button,
  buttonVariants,
  cn,
  NotificationInbox,
} from "@trieoh/ui-solid";
import { createMemo, Show } from "solid-js";
import Handover from "~icons/lucide/arrow-right-left";
import Key from "~icons/lucide/key-round";
import Mail from "~icons/lucide/mail";
import Shield from "~icons/lucide/shield-alert";
import Trash from "~icons/lucide/trash-2";
import Undo from "~icons/lucide/undo-2";
import Unplug from "~icons/lucide/unplug";
import UserCheck from "~icons/lucide/user-check";
import Webhook from "~icons/lucide/webhook";
import {
  invitationsQuery,
  useInvitationResponse,
} from "@/features/organizations/api";
import {
  useOpenTransfers,
  useTransferResponse,
} from "@/features/transfers/api";
import { answerProblems } from "@/features/transfers/model/transfer";
import { dateTimeText } from "@/shared/lib/dates";
import { act, ask } from "@/shared/lib/act";
import { useNotifications, useReadNotifications } from "../api";
import {
  notificationActions,
  notificationLink,
  notificationTexts,
} from "../model/notification";

const icons: Record<NotificationKind, typeof Mail> = {
  seller_disconnected: Unplug,
  webhook_failing: Webhook,
  dispute_opened: Shield,
  dispute_lost: Shield,
  high_refunds: Undo,
  invitation: Mail,
  invitation_accepted: UserCheck,
  transfer_offered: Handover,
  transfer_accepted: Handover,
  deleted: Trash,
  replace_keys: Key,
};
const small = "h-7 px-3 text-xs";

export function Notifications() {
  const { auth } = useAuth();
  const list = useNotifications();
  const read = useReadNotifications();
  const verified = () => Boolean(auth.profile()?.verified_at);
  const has = (kind: NotificationKind) =>
    list.items().some((item) => item.kind === kind);
  const invitations = useQuery(() =>
    invitationsQuery(auth.profile()?.id, verified() && has("invitation")),
  );
  const transfers = useOpenTransfers(() => has("transfer_offered"));
  const invitation = useInvitationResponse();
  const transfer = useTransferResponse();
  const busy = () =>
    read.result().isPending ||
    invitation.result().isPending ||
    transfer.result().isPending;

  // Reading is not worth a message when it fails: it just stays unread.
  const markRead = (id?: string) =>
    void read.mutateAsync(id).catch(() => undefined);

  /** Answers to this one are still open. */
  function open(item: Notification) {
    const waiting =
      item.kind === "invitation"
        ? invitations().data
        : item.kind === "transfer_offered"
          ? transfers().data
          : undefined;
    return waiting?.some(({ id }) => id === item.reference_id) ?? false;
  }
  /** Without a confirmed e-mail there is no answering here, only that page. */
  const linkOf = (item: Notification) =>
    item.kind === "invitation" && verified()
      ? undefined
      : notificationLink(item);
  function answer(item: Notification, accept: boolean) {
    const invited = item.kind === "invitation";
    const accepted = invited
      ? "Convite aceito."
      : `${item.details.name} agora é sua.`;
    const declined = invited ? "Convite recusado." : "Transferência recusada.";
    return act(
      ask(
        () =>
          (invited ? invitation : transfer).mutateAsync({
            id: item.reference_id,
            accept,
          }),
        "Não foi possível responder. Tente de novo.",
        invited ? {} : answerProblems,
      ),
      {
        done: accept ? accepted : declined,
        after: () => {
          if (!item.read_at) markRead(item.id);
        },
      },
    );
  }
  function Actions(props: { item: Notification; close: () => void }) {
    return (
      <Show
        when={open(props.item)}
        fallback={
          <Show when={linkOf(props.item)}>
            {(link) => (
              <Link
                {...link()}
                class={cn(
                  buttonVariants({ variant: "outline", size: "sm" }),
                  small,
                )}
                onClick={() => {
                  if (!props.item.read_at) markRead(props.item.id);
                  props.close();
                }}
              >
                {notificationActions[props.item.kind]}
              </Link>
            )}
          </Show>
        }
      >
        <Button
          size="sm"
          class={small}
          disabled={busy()}
          onClick={() => void answer(props.item, true)}
        >
          Aceitar
        </Button>
        <Button
          size="sm"
          variant="outline"
          class={small}
          disabled={busy()}
          onClick={() => void answer(props.item, false)}
        >
          Recusar
        </Button>
      </Show>
    );
  }
  // Apart from the query, whose every change would make all the rows again.
  const page = createMemo(() => list.query().data);
  const items = createMemo(() =>
    page()?.items.map((item) => ({
      id: item.id,
      icon: icons[item.kind],
      title: notificationTexts[item.kind],
      summary: item.details.name,
      date: item.created_at,
      dateText: dateTimeText(item.created_at),
      unread: !item.read_at,
      actions: (close: () => void) => <Actions item={item} close={close} />,
    })),
  );
  return (
    <NotificationInbox
      triggerClass="rounded-md"
      unreadCount={list.unread()}
      loading={list.query().isPending}
      error={list.query().isError}
      onRetry={() => void list.query().refetch()}
      onOpen={() => void list.query().refetch()}
      busy={busy()}
      onMarkRead={markRead}
      onMarkAllRead={() => markRead()}
      onPrevious={list.page() > 1 ? list.previous : undefined}
      onNext={list.hasNext() ? list.next : undefined}
      labels={{
        emptyDescription:
          "Disputas, webhooks com falha e convites aparecem aqui.",
      }}
      items={items()}
    />
  );
}

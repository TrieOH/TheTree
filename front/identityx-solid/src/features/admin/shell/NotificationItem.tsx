import type { Notification } from "@trieoh/identityx-api/schemas";
import { Button, cn } from "@trieoh/ui-solid";
import { dynamicComponent, Show } from "solid-js";
import ArrowRightLeft from "~icons/lucide/arrow-right-left";
import Ban from "~icons/lucide/ban";
import Bell from "~icons/lucide/bell";
import Check from "~icons/lucide/check";
import FileText from "~icons/lucide/file-text";
import Flag from "~icons/lucide/flag";
import ShieldCheck from "~icons/lucide/shield-check";
import TriangleAlert from "~icons/lucide/triangle-alert";
import UserPlus from "~icons/lucide/user-plus";
import { formatTimestamp } from "@/features/domains/model";

const NOTIFICATION_TITLES: Record<string, string> = {
  api_keys_left: "API keys still active",
  org_invitation: "Organization invitation",
  project_invitation: "Project invitation",
  legal_document_published: "Legal document published",
  legal_document_withdrawn: "Legal document withdrawn",
  legal_notice_failed: "Legal notice failed",
  legal_draft_unscheduled: "Legal draft unscheduled",
  ownership_transfer: "Ownership transfer request",
  ownership_transfer_accepted: "Ownership transfer accepted",
  ownership_transfer_declined: "Ownership transfer declined",
  project_banned: "Project banned",
  project_unbanned: "Project unbanned",
  project_warning: "Project warning",
  project_verification_grace: "Verification grace period",
  project_verification_grace_ending: "Verification grace ending soon",
  project_verification_lost: "Project verification lost",
  project_user_limit: "Project user limit reached",
  project_report: "New project report",
};

/** The first match wins, so the specific patterns come before the broad ones. */
const NOTIFICATION_ICONS = [
  [/invitation/, UserPlus],
  [/ownership_transfer/, ArrowRightLeft],
  [/^legal_/, FileText],
  [/banned/, Ban],
  [/report/, Flag],
  [/warning|limit|api_keys_left/, TriangleAlert],
  [/verification/, ShieldCheck],
] as const;

function notificationIcon(kind: string) {
  return (
    NOTIFICATION_ICONS.find(([pattern]) => pattern.test(kind))?.[1] ?? Bell
  );
}

function notificationTitle(kind: string): string {
  return NOTIFICATION_TITLES[kind] ?? kind.replaceAll("_", " ");
}

function notificationSummary(item: Notification): string {
  if (item.kind === "api_keys_left") {
    const { project_name, keys } = item.payload;
    return `A member left or was banned from ${project_name}. ${keys} API ${Number(keys) === 1 ? "key they created is" : "keys they created are"} still active. Review and revoke any that are no longer needed.`;
  }
  return String(
    item.payload.target_name ??
      item.payload.project_name ??
      item.payload.message ??
      item.payload.reason ??
      "",
  );
}

export function NotificationItem(props: {
  item: Notification;
  busy: boolean;
  onAcceptInvite: (id: string) => void;
  onDeclineInvite: (id: string) => void;
  onAcceptTransfer: (id: string) => void;
  onDeclineTransfer: (id: string) => void;
  onMarkRead: (id: string) => void;
}) {
  const invitationId = () =>
    String(props.item.payload.invitation_id ?? props.item.reference_id ?? "");
  const transferId = () =>
    typeof props.item.payload.transfer_id === "string"
      ? props.item.payload.transfer_id
      : "";
  const isPendingInvite = () =>
    Boolean(invitationId()) &&
    (props.item.kind === "org_invitation" ||
      props.item.kind === "project_invitation") &&
    props.item.payload.status === "pending";
  const isPendingTransfer = () =>
    Boolean(transferId()) &&
    props.item.kind === "ownership_transfer" &&
    props.item.payload.status === "pending";
  const unread = () => !props.item.read_at;
  const Icon = dynamicComponent(() => notificationIcon(props.item.kind));

  return (
    <article
      class={cn(
        "flex items-start gap-3 px-4 py-3 transition-colors",
        unread() && "bg-accent/5",
      )}
    >
      <span
        aria-hidden="true"
        class={cn(
          "grid size-8 shrink-0 place-items-center rounded-full",
          unread()
            ? "bg-accent/15 text-accent"
            : "bg-muted text-muted-foreground",
        )}
      >
        <Icon class="size-3.5" />
      </span>

      <div class="min-w-0 flex-1">
        <div class="flex min-h-6 items-center justify-between gap-2">
          <p
            class={cn(
              "truncate text-[13px]",
              unread()
                ? "font-semibold text-foreground"
                : "font-medium text-muted-foreground",
            )}
          >
            {notificationTitle(props.item.kind)}
          </p>
          <Show when={unread()}>
            <Button
              size="icon"
              variant="ghost"
              title="Mark as read"
              aria-label="Mark as read"
              class="touch-target -mr-1 size-6 shrink-0 text-muted-foreground"
              disabled={props.busy}
              onClick={() => props.onMarkRead(props.item.id)}
            >
              <Check class="size-3.5" aria-hidden="true" />
            </Button>
          </Show>
        </div>

        <Show when={notificationSummary(props.item) || props.item.payload.role}>
          <p class="text-xs leading-relaxed text-foreground/80 wrap-break-word">
            {notificationSummary(props.item)}
            <Show when={props.item.payload.role}>
              {" · "}
              <span class="capitalize">{String(props.item.payload.role)}</span>
            </Show>
          </p>
        </Show>
        <time
          datetime={props.item.created_at}
          class="mt-0.5 block text-[11px] text-muted-foreground"
        >
          {formatTimestamp(props.item.created_at)}
        </time>

        <Show when={isPendingTransfer()}>
          <Decision
            busy={props.busy}
            onAccept={() => props.onAcceptTransfer(transferId())}
            onDecline={() => props.onDeclineTransfer(transferId())}
          />
        </Show>
        <Show when={isPendingInvite()}>
          <Decision
            busy={props.busy}
            onAccept={() => props.onAcceptInvite(invitationId())}
            onDecline={() => props.onDeclineInvite(invitationId())}
          />
        </Show>
      </div>
    </article>
  );
}

function Decision(props: {
  busy: boolean;
  onAccept: () => void;
  onDecline: () => void;
}) {
  return (
    <div class="mt-2.5 flex items-center gap-2">
      <Button
        size="sm"
        class="h-7 px-3 text-xs"
        disabled={props.busy}
        onClick={props.onAccept}
      >
        Accept
      </Button>
      <Button
        size="sm"
        variant="outline"
        class="h-7 px-3 text-xs"
        disabled={props.busy}
        onClick={props.onDecline}
      >
        Decline
      </Button>
    </div>
  );
}

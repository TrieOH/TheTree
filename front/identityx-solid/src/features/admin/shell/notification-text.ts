import type { Notification } from "@trieoh/identityx-api/schemas";
import ArrowRightLeft from "~icons/lucide/arrow-right-left";
import Ban from "~icons/lucide/ban";
import Bell from "~icons/lucide/bell";
import FileText from "~icons/lucide/file-text";
import Flag from "~icons/lucide/flag";
import ShieldCheck from "~icons/lucide/shield-check";
import TriangleAlert from "~icons/lucide/triangle-alert";
import UserPlus from "~icons/lucide/user-plus";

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

export function notificationIcon(kind: string) {
  return (
    NOTIFICATION_ICONS.find(([pattern]) => pattern.test(kind))?.[1] ?? Bell
  );
}

export function notificationTitle(kind: string): string {
  return NOTIFICATION_TITLES[kind] ?? kind.replaceAll("_", " ");
}

export function notificationSummary(item: Notification): string {
  if (item.kind === "api_keys_left") {
    const { project_name, keys } = item.payload;
    return `A member left or was banned from ${project_name}. ${keys} API ${Number(keys) === 1 ? "key they created is" : "keys they created are"} still active. Review and revoke any that are no longer needed.`;
  }
  const { target_name, project_name, message, reason, role } = item.payload;
  const about = String(target_name ?? project_name ?? message ?? reason ?? "");
  const as = String(role ?? "");
  return [about, as.charAt(0).toUpperCase() + as.slice(1)]
    .filter(Boolean)
    .join(" · ");
}

/** What is still waiting for this person's answer, if anything. */
export function pendingAnswer(
  item: Notification,
): { kind: "invitation" | "transfer"; id: string } | undefined {
  const { status, invitation_id, transfer_id } = item.payload;
  if (status !== "pending") return;
  if (item.kind === "org_invitation" || item.kind === "project_invitation") {
    const id = String(invitation_id ?? item.reference_id ?? "");
    return id ? { kind: "invitation", id } : undefined;
  }
  if (item.kind === "ownership_transfer" && typeof transfer_id === "string")
    return transfer_id ? { kind: "transfer", id: transfer_id } : undefined;
}

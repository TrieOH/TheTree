import { assertDataResponse } from "@/shared/lib/api-response";
import { appQueryClient } from "@/shared/lib/query-client";
import {
  acceptInvitation,
  acceptTransfer,
  declineInvitation,
  declineTransfer,
  listMyNotifications,
  markAllNotificationsRead,
  markNotificationRead,
} from "@trieoh/identityx-api";
import { refreshMembership } from "./invitations";
import { notificationKeys } from "./query-keys";

export const INBOX_PAGE_SIZE = 10;

export function notificationsPageQueryOptions(offset: number) {
  return {
    queryKey: notificationKeys.page(offset),
    queryFn: async () => {
      const r = await listMyNotifications({ offset, limit: INBOX_PAGE_SIZE });
      assertDataResponse(r);
      return r.data;
    },
  };
}

async function invalidateNotifications() {
  await appQueryClient.invalidateQueries({
    queryKey: notificationKeys.all,
  });
}

export async function markAllRead() {
  await markAllNotificationsRead();
  await invalidateNotifications();
}

export async function markOneRead(notificationId: string) {
  await markNotificationRead(notificationId);
  await invalidateNotifications();
}

export async function acceptInboxInvitation(invitationId: string) {
  const result = await acceptInvitation(invitationId);
  assertDataResponse(result);
  await refreshMembership(result.data);
  await invalidateNotifications();
}

export async function declineInboxInvitation(invitationId: string) {
  await declineInvitation(invitationId);
  await invalidateNotifications();
}

export async function acceptInboxTransfer(transferId: string) {
  await acceptTransfer(transferId, {});
  await invalidateNotifications();
}

export async function declineInboxTransfer(transferId: string) {
  await declineTransfer(transferId);
  await invalidateNotifications();
}

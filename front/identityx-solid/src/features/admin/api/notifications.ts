import {
  acceptInvitationMutation,
  change,
  declineInvitationMutation,
  acceptTransferMutation,
  declineTransferMutation,
  listMyNotificationsQuery,
  markAllNotificationsReadMutation,
  markNotificationReadMutation,
} from "@gen/queries";
import { appQueryClient } from "@/shared/lib/query-client";
import { refreshMembership } from "./invitations";
import { INBOX_PAGE_SIZE, notificationKeys } from "./query-keys";

export { INBOX_PAGE_SIZE };

export function notificationsPageQueryOptions(offset: number) {
  return listMyNotificationsQuery({ offset, limit: INBOX_PAGE_SIZE });
}

export async function markAllRead() {
  await markAllNotificationsReadMutation(appQueryClient, {
    refresh: [listMyNotificationsQuery],
  }).mutationFn(undefined);
}

export async function markOneRead(notificationId: string) {
  const filter = { queryKey: notificationKeys.all };
  const pages = appQueryClient.getQueriesData<{
    items: { id: string; read_at?: string | null }[];
  }>(filter);
  const unread = pages.some(([, page]) =>
    page?.items.some((item) => item.id === notificationId && !item.read_at),
  );
  const canPatch = unread && !appQueryClient.isFetching(filter);

  await markNotificationReadMutation(appQueryClient, {
    ...(canPatch
      ? {
          update: (_input, saved) =>
            saved.read_at
              ? [
                  change(listMyNotificationsQuery, (page) => ({
                    ...page,
                    unread_count: Math.max(0, page.unread_count - 1),
                    items: page.items.map((item) =>
                      item.id === notificationId ? saved : item,
                    ),
                  })),
                ]
              : [],
        }
      : {}),
    refresh: canPatch ? false : [listMyNotificationsQuery],
  }).mutationFn({ notificationId });
}

export async function acceptInboxInvitation(invitationId: string) {
  const result = await acceptInvitationMutation(appQueryClient, {
    refresh: [listMyNotificationsQuery],
  }).mutationFn({ invitationId });
  await refreshMembership(result);
}

export async function declineInboxInvitation(invitationId: string) {
  await declineInvitationMutation(appQueryClient, {
    refresh: [listMyNotificationsQuery],
  }).mutationFn({ invitationId });
}

export async function acceptInboxTransfer(transferId: string) {
  await acceptTransferMutation(appQueryClient, {
    refresh: [listMyNotificationsQuery],
  }).mutationFn({ transferId, data: {} });
}

export async function declineInboxTransfer(transferId: string) {
  await declineTransferMutation(appQueryClient, {
    refresh: [listMyNotificationsQuery],
  }).mutationFn({ transferId });
}

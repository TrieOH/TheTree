import {
  change,
  listMyNotificationsQuery,
  readAllNotificationsMutation,
  readNotificationMutation,
} from "@gen/queries";
import type { NotificationList } from "@trieoh/payssage-api/schemas";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import {
  useMutation,
  usePagedQuery,
  useQueryClient,
} from "@trieoh/front-core-solid";
import { markRead } from "../model/notification";

const LIMIT = 10;

export function useNotifications() {
  const { auth } = useAuth();
  const list = usePagedQuery((cursor) => ({
    ...listMyNotificationsQuery({ limit: LIMIT, cursor }),
    enabled: Boolean(auth.profile()),
    staleTime: 60_000,
    refetchInterval: 5 * 60_000,
  }));
  return {
    ...list,
    /** Of every page, which is more than what a list says of itself. */
    unread: () =>
      (list.query().data as NotificationList | undefined)?.unread_count ?? 0,
  };
}
/** Marks one as read, or all of them. */
export function useReadNotifications() {
  const client = useQueryClient();
  const read = (id?: string) => [
    change(listMyNotificationsQuery, (page) =>
      markRead(page, new Date().toISOString(), id),
    ),
  ];
  const one = readNotificationMutation(client, {
    update: ({ notificationId }) => read(notificationId),
  });
  const all = readAllNotificationsMutation(client, { update: () => read() });
  return useMutation({
    mutationFn: (id?: string) =>
      id ? one.mutationFn({ notificationId: id }) : all.mutationFn(undefined),
  });
}

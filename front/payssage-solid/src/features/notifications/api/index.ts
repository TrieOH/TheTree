import {
  listMyNotificationsQuery,
  readAllNotificationsMutation,
  readNotificationMutation,
} from "@gen/queries";
import type { NotificationList } from "@trieoh/payssage-api/schemas";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useMutation, usePagedQuery } from "@trieoh/front-core-solid";
import { send } from "@/shared/lib/queries";
import { useCache } from "@/shared/lib/use-cache";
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
  const { client } = useCache();
  return useMutation({
    mutationFn: (id?: string) =>
      id
        ? send(readNotificationMutation, { notificationId: id })
        : send(readAllNotificationsMutation, undefined),
    onSuccess: (_, id) => {
      client.setQueriesData<NotificationList>(
        { queryKey: listMyNotificationsQuery.queryKey },
        (page) => page && markRead(page, new Date().toISOString(), id),
      );
    },
  });
}

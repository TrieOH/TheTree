import {
  listMyNotifications,
  readAllNotifications,
  readNotification,
} from "@trieoh/payssage-api";
import type { NotificationList } from "@trieoh/payssage-api/schemas";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useMutation } from "@trieoh/front-core-solid";
import { dataOf, done, type Signal } from "@/shared/lib/api-response";
import { usePagedQuery } from "@/shared/lib/paged-query";
import { notificationKeys } from "@/shared/lib/query-keys";
import { useCache } from "@/shared/lib/use-cache";
import { markRead } from "../model/notification";

const LIMIT = 10;

export function useNotifications() {
  const { auth } = useAuth();
  const list = usePagedQuery((cursor) => ({
    queryKey: notificationKeys.list(auth.profile()?.id, cursor),
    enabled: Boolean(auth.profile()),
    staleTime: 60_000,
    refetchInterval: 5 * 60_000,
    queryFn: ({ signal }: Signal) =>
      dataOf(listMyNotifications({ limit: LIMIT, cursor }, { signal })),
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
  const { client, actorId } = useCache();
  return useMutation({
    mutationFn: (id?: string) =>
      done(id ? readNotification(id) : readAllNotifications()),
    onSuccess: (_, id) => {
      client.setQueriesData<NotificationList>(
        { queryKey: [...notificationKeys.all, actorId()] },
        (page) => page && markRead(page, new Date().toISOString(), id),
      );
    },
  });
}

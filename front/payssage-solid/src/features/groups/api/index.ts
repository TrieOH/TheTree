import { getGroup, listGroups, saveGroup } from "@trieoh/payssage-api";
import type { Group, Wallet } from "@trieoh/payssage-api/schemas";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useMutation, useQuery } from "@trieoh/front-core-solid";
import { dataOf, itemsOf, type Signal } from "@/shared/lib/api-response";
import { LIVE } from "@/shared/lib/query-client";
import { groupKeys } from "@/shared/lib/query-keys";
import { useCache } from "@/shared/lib/use-cache";

export const groupsQuery = (actorId: string | undefined, wallet: Wallet) => ({
  queryKey: groupKeys.list(actorId, wallet.id),
  // The app makes them as it sells.
  staleTime: LIVE,
  queryFn: ({ signal }: Signal) => itemsOf(listGroups(wallet.id, { signal })),
});
/** One group with what was paid in it, on the side the wallet is on. */
export const groupQuery = (
  actorId: string | undefined,
  wallet: Wallet,
  id: string,
) => ({
  queryKey: groupKeys.one(actorId, wallet.id, id, wallet.sandbox),
  staleTime: LIVE,
  queryFn: ({ signal }: Signal) =>
    dataOf(
      getGroup(
        wallet.id,
        encodeURIComponent(id),
        { sandbox: wallet.sandbox },
        { signal },
      ),
    ),
});

export function useGroups(wallet: Wallet) {
  const { auth } = useAuth();
  return useQuery(() => groupsQuery(auth.profile()?.id, wallet));
}
export function useGroup(wallet: Wallet, id: string) {
  const { auth } = useAuth();
  return useQuery(() => groupQuery(auth.profile()?.id, wallet, id));
}
export function useSaveGroup(wallet: Wallet) {
  const { client, actorId, edit } = useCache();
  return useMutation({
    mutationFn: ({ id, label }: { id: string; label: string }) =>
      dataOf(saveGroup(wallet.id, encodeURIComponent(id), { label })),
    onSuccess: async (group) => {
      // The newest first, as the API lists them.
      await edit<Group>(groupKeys.list(actorId(), wallet.id), (groups) =>
        groups.some(({ id }) => id === group.id)
          ? groups.map((old) => (old.id === group.id ? group : old))
          : [group, ...groups],
      );
      // This answer has no totals, and they didn't change.
      client.setQueriesData<Group>(
        { queryKey: groupKeys.one(actorId(), wallet.id, group.id) },
        (open) => open && { ...open, label: group.label },
      );
    },
  });
}

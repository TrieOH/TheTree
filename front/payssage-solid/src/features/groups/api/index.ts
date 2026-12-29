import type { Group, Wallet } from "@trieoh/payssage-api/schemas";
import {
  getGroupQuery,
  listGroupsQuery,
  saveGroupMutation,
} from "@gen/queries";
import { useMutation, useQuery } from "@trieoh/front-core-solid";
import { send } from "@/shared/lib/queries";
import { LIVE } from "@/shared/lib/query-client";
import { useCache } from "@/shared/lib/use-cache";

export const groupsQuery = (wallet: Wallet) => ({
  ...listGroupsQuery(wallet.id),
  // The app makes them as it sells.
  staleTime: LIVE,
});

export const useGroups = (wallet: Wallet) =>
  useQuery(() => groupsQuery(wallet));
/** One group with what was paid in it, on the side the wallet is on. */
export const useGroup = (wallet: Wallet, id: string) =>
  useQuery(() => ({
    ...getGroupQuery(wallet.id, id, {
      sandbox: wallet.sandbox,
    }),
    staleTime: LIVE,
  }));
export function useSaveGroup(wallet: Wallet) {
  const { client, edit } = useCache();
  return useMutation({
    mutationFn: ({ id, label }: { id: string; label: string }) =>
      send(saveGroupMutation, {
        walletId: wallet.id,
        groupId: id,
        data: { label },
      }),
    onSuccess: async (group) => {
      // The newest first, as the API lists them.
      await edit(listGroupsQuery(wallet.id), (groups) =>
        groups.some(({ id }) => id === group.id)
          ? groups.map((old) => (old.id === group.id ? group : old))
          : [group, ...groups],
      );
      const { queryKey } = getGroupQuery(wallet.id, group.id);
      // This answer has no totals, and they didn't change.
      client.setQueriesData<Group>(
        { queryKey },
        (open) => open && { ...open, label: group.label },
      );
    },
  });
}

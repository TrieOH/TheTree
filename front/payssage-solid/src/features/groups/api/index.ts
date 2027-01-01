import type { Group, Wallet } from "@trieoh/payssage-api/schemas";
import { useSaveGroupForm } from "@gen/forms";
import { change, getGroupQuery, listGroupsQuery } from "@gen/queries";
import { useQuery } from "@trieoh/front-core-solid";
import { auditLog } from "@/shared/lib/queries";
import { LIVE } from "@/shared/lib/query-client";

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
/** Creates the group with the ID the person types, or renames the one it is. */
export function useGroupForm(
  wallet: Wallet,
  group: () => { id: string; label?: string },
  onSaved: (group: Group) => void,
) {
  return useSaveGroupForm(
    () => ({
      walletId: wallet.id,
      groupId: group().id,
      label: group().label,
    }),
    {
      keepEdits: true,
      refresh: auditLog,
      update: (_, saved) => [
        // The newest first, as the API lists them.
        change(listGroupsQuery(wallet.id), (groups) =>
          groups.some(({ id }) => id === saved.id)
            ? groups.map((old) => (old.id === saved.id ? saved : old))
            : [saved, ...groups],
        ),
        // This answer has no totals, and they didn't change.
        change(getGroupQuery, (open) =>
          open.wallet_id === wallet.id && open.id === saved.id
            ? { ...open, label: saved.label }
            : open,
        ),
      ],
      onSuccess: onSaved,
    },
  );
}

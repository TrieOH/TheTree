import type { ListWalletsParams } from "@trieoh/payssage-api/schemas";
import {
  deleteOrganizationMutation,
  deleteWalletMutation,
  listIntentsByProfileQuery,
  listMyTransfersQuery,
  listOrganizationsQuery,
  listWalletsQuery,
  previewOrganizationDeletionQuery,
  previewWalletDeletionQuery,
  restoreOrganizationMutation,
  restoreWalletMutation,
} from "@gen/queries";
import {
  useMutation,
  useQuery,
  useQueryClient,
} from "@trieoh/front-core-solid";
import { everyTime, send } from "@/shared/lib/queries";
import { useRefresh } from "@/shared/lib/use-refresh";
import type { Deletable } from "../model/deletion";

const calls = {
  wallet: {
    preview: previewWalletDeletionQuery,
    remove: (walletId: string) => send(deleteWalletMutation, { walletId }),
    restore: (walletId: string) => send(restoreWalletMutation, { walletId }),
  },
  organization: {
    preview: previewOrganizationDeletionQuery,
    remove: (organizationId: string) =>
      send(deleteOrganizationMutation, { organizationId }),
    restore: (organizationId: string) =>
      send(restoreOrganizationMutation, { organizationId }),
  },
};

/** What would be erased, and what has to finish first. */
export const useDeletionPreview = (kind: Deletable, id: string) =>
  useQuery({ ...calls[kind].preview(id), ...everyTime });

function useChange(kind: Deletable, action: "remove" | "restore") {
  const client = useQueryClient();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: (id: string) => calls[kind][action](id),
    onSuccess: async (_, id) => {
      const wallets = client.invalidateQueries({
        queryKey: listWalletsQuery.queryKey,
        // The page of a deleted organization is still open, and the API would
        // refuse its wallets.
        predicate: ({ queryKey }) =>
          action === "restore" ||
          (queryKey.at(-1) as ListWalletsParams).organization_id !== id,
      });
      const others = refresh(
        // What was offered to someone else is taken back.
        listMyTransfersQuery,
        listIntentsByProfileQuery,
        // An organization takes its wallets with it, both ways.
        ...(kind === "organization" ? [listOrganizationsQuery] : []),
      );
      // The page of what was deleted closes first, or it would say it is gone.
      if (action === "restore") await Promise.all([wallets, others]);
    },
  });
}
export const useDelete = (kind: Deletable) => useChange(kind, "remove");
export const useRestore = (kind: Deletable) => useChange(kind, "restore");

/** The ones that can still be restored, of the account or of an organization. */
export const useDeletedWallets = (org: () => string | undefined) =>
  useQuery(() => listWalletsQuery({ organization_id: org(), deleted: true }));
export const useDeletedOrganizations = () =>
  useQuery(() => listOrganizationsQuery({ deleted: true }));

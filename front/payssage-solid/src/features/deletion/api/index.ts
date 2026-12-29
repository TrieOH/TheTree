import {
  deleteOrganization,
  deleteWallet,
  listOrganizations,
  listWallets,
  previewOrganizationDeletion,
  previewWalletDeletion,
  restoreOrganization,
  restoreWallet,
} from "@trieoh/payssage-api";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useMutation, useQuery } from "@trieoh/front-core-solid";
import { dataOf, done, itemsOf, type Signal } from "@/shared/lib/api-response";
import {
  organizationKeys,
  previewKeys,
  transactionKeys,
  transferKeys,
  walletKeys,
} from "@/shared/lib/query-keys";
import { useCache } from "@/shared/lib/use-cache";
import type { Deletable } from "../model/deletion";

const calls = {
  wallet: {
    preview: previewWalletDeletion,
    remove: deleteWallet,
    restore: restoreWallet,
  },
  organization: {
    preview: previewOrganizationDeletion,
    remove: deleteOrganization,
    restore: restoreOrganization,
  },
};

/** What would be erased, and what has to finish first. */
export function useDeletionPreview(kind: Deletable, id: string) {
  return useQuery({
    queryKey: previewKeys.deletion(kind, id),
    staleTime: 0,
    gcTime: 0,
    queryFn: ({ signal }: Signal) =>
      dataOf(calls[kind].preview(id, { signal })),
  });
}
function useChange(kind: Deletable, action: "remove" | "restore") {
  const { client, actorId, refresh } = useCache();
  return useMutation({
    mutationFn: (id: string) => done(calls[kind][action](id)),
    onSuccess: async (_, id) => {
      const wallets = client.invalidateQueries({
        queryKey: walletKeys.all,
        // The page of a deleted organization is still open, and the API would
        // refuse its wallets.
        predicate: ({ queryKey }) => action === "restore" || queryKey[2] !== id,
      });
      const others = refresh(
        // What was offered to someone else is taken back.
        transferKeys.all,
        transactionKeys.every(actorId()),
        // An organization takes its wallets with it, both ways.
        ...(kind === "organization"
          ? [
              organizationKeys.list(actorId()),
              organizationKeys.deleted(actorId()),
            ]
          : []),
      );
      // The page of what was deleted closes first, or it would say it is gone.
      if (action === "restore") await Promise.all([wallets, others]);
    },
  });
}
export const useDelete = (kind: Deletable) => useChange(kind, "remove");
export const useRestore = (kind: Deletable) => useChange(kind, "restore");

/** The ones that can still be restored, of the account or of an organization. */
export function useDeletedWallets(org: () => string | undefined) {
  const { auth } = useAuth();
  return useQuery(() => ({
    queryKey: walletKeys.deleted(auth.profile()?.id, org()),
    queryFn: async ({ signal }: Signal) =>
      (
        await dataOf(
          listWallets({ organization_id: org(), deleted: true }, { signal }),
        )
      ).items,
  }));
}
export function useDeletedOrganizations() {
  const { auth } = useAuth();
  return useQuery(() => ({
    queryKey: organizationKeys.deleted(auth.profile()?.id),
    queryFn: ({ signal }: Signal) =>
      itemsOf(listOrganizations({ deleted: true }, { signal })),
  }));
}

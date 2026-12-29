import type { Wallet, WalletKey } from "@trieoh/payssage-api/schemas";
import { useCreateWalletKeyForm } from "@gen/forms";
import {
  listWalletKeysQuery,
  revokeWalletKeyMutation,
  updateWalletKeyMutation,
} from "@gen/queries";
import { useMutation, useQuery } from "@trieoh/front-core-solid";
import { patch, put } from "@/shared/lib/cached-list";
import { formErrors } from "@/shared/lib/forms";
import { auditLog, send } from "@/shared/lib/queries";
import { useCache } from "@/shared/lib/use-cache";

export const useKeys = (wallet: Wallet) =>
  useQuery(() => listWalletKeysQuery(wallet.id));

export function useKeyForm(
  wallet: Wallet,
  onCreated: (secret: string) => void,
) {
  const { edit } = useCache();
  return useCreateWalletKeyForm(() => ({ walletId: wallet.id }), {
    refresh: auditLog,
    errors: formErrors("Não foi possível criar a chave. Tente de novo."),
    onSuccess: async ({ key, ...created }) => {
      // The secret is only for the dialog that shows it once.
      onCreated(key);
      await edit(listWalletKeysQuery(wallet.id), put<WalletKey>(created));
    },
  });
}
export function useChangeKey(wallet: Wallet) {
  const { edit, refresh } = useCache();
  const list = listWalletKeysQuery(wallet.id);
  return useMutation({
    mutationFn: ({ id, canRefund }: { id: string; canRefund: boolean }) =>
      send(updateWalletKeyMutation, {
        walletId: wallet.id,
        keyId: id,
        data: { can_refund: canRefund },
      }),
    // The switch stays where the person put it while the API answers.
    onMutate: ({ id, canRefund }) =>
      edit(list, patch(id, { can_refund: canRefund })),
    onSuccess: (key) => edit(list, put(key)),
    onError: () => refresh(list),
  });
}
export function useRevokeKey(wallet: Wallet) {
  const { edit } = useCache();
  return useMutation({
    mutationFn: (keyId: string) =>
      send(revokeWalletKeyMutation, { walletId: wallet.id, keyId }),
    onSuccess: (_, id) =>
      edit(
        listWalletKeysQuery(wallet.id),
        patch(id, { revoked_at: new Date().toISOString() }),
      ),
  });
}

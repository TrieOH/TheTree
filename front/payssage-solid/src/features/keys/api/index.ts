import type { Wallet, WalletKey } from "@trieoh/payssage-api/schemas";
import { useCreateWalletKeyForm } from "@gen/forms";
import {
  change,
  listWalletKeysQuery,
  revokeWalletKeyMutation,
  updateWalletKeyMutation,
} from "@gen/queries";
import {
  useMutation,
  useQuery,
  useQueryClient,
} from "@trieoh/front-core-solid";
import { patch, put } from "@/shared/lib/cached-list";
import { formErrors } from "@/shared/lib/forms";
import { auditLog } from "@/shared/lib/queries";
import { useRefresh } from "@/shared/lib/use-refresh";

export const useKeys = (wallet: Wallet) =>
  useQuery(() => listWalletKeysQuery(wallet.id));

export const useKeyForm = (
  wallet: Wallet,
  onCreated: (secret: string) => void,
) =>
  useCreateWalletKeyForm(() => ({ walletId: wallet.id }), {
    refresh: auditLog,
    // The secret is only for the dialog that shows it once.
    update: (_, { key: _secret, ...created }) => [
      change(listWalletKeysQuery(wallet.id), put<WalletKey>(created)),
    ],
    errors: formErrors("Não foi possível criar a chave. Tente de novo."),
    onSuccess: ({ key }) => onCreated(key),
  });
export function useChangeKey(wallet: Wallet) {
  const client = useQueryClient();
  const refresh = useRefresh();
  const list = listWalletKeysQuery(wallet.id);
  const { mutationFn } = updateWalletKeyMutation(client, {
    update: (_, key) => [change(list, put(key))],
  });
  return useMutation({
    mutationFn: ({ id, canRefund }: { id: string; canRefund: boolean }) =>
      mutationFn({
        walletId: wallet.id,
        keyId: id,
        data: { can_refund: canRefund },
      }),
    // The switch stays where the person put it while the API answers.
    onMutate: async ({ id, canRefund }) => {
      await client.cancelQueries({ queryKey: list.queryKey, exact: true });
      client.setQueryData<WalletKey[]>(
        list.queryKey,
        (keys) => keys && patch<WalletKey>(id, { can_refund: canRefund })(keys),
      );
    },
    onError: () => refresh(list),
  });
}
export function useRevokeKey(wallet: Wallet) {
  const { mutationFn } = revokeWalletKeyMutation(useQueryClient(), {
    // It stays in the list, as one that was revoked.
    update: ({ keyId }) => [
      change(
        listWalletKeysQuery(wallet.id),
        patch(keyId, { revoked_at: new Date().toISOString() }),
      ),
    ],
  });
  return useMutation({
    mutationFn: (keyId: string) => mutationFn({ walletId: wallet.id, keyId }),
  });
}

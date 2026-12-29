import {
  createWalletKey,
  listWalletKeys,
  revokeWalletKey,
  updateWalletKey,
} from "@trieoh/payssage-api";
import type {
  CreateWalletKeyRequest,
  Wallet,
  WalletKey,
} from "@trieoh/payssage-api/schemas";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useMutation, useQuery } from "@trieoh/front-core-solid";
import { dataOf, done, itemsOf, type Signal } from "@/shared/lib/api-response";
import { patch, put } from "@/shared/lib/cached-list";
import { keyKeys } from "@/shared/lib/query-keys";
import { useCache } from "@/shared/lib/use-cache";

export const keysQuery = (actorId: string | undefined, wallet: Wallet) => ({
  queryKey: keyKeys.list(actorId, wallet.id),
  queryFn: ({ signal }: Signal) =>
    itemsOf(listWalletKeys(wallet.id, { signal })),
});
export function useKeys(wallet: Wallet) {
  const { auth } = useAuth();
  return useQuery(() => keysQuery(auth.profile()?.id, wallet));
}

function useChange<Input, Output>(
  wallet: Wallet,
  change: (input: Input) => Promise<Output>,
  edit: (output: Output, input: Input) => (keys: WalletKey[]) => WalletKey[],
) {
  const cache = useCache();
  return useMutation({
    mutationFn: change,
    onSuccess: (output: Output, input: Input) =>
      cache.edit(keyKeys.list(cache.actorId(), wallet.id), edit(output, input)),
  });
}
export const useCreateKey = (wallet: Wallet) =>
  useChange(
    wallet,
    (input: CreateWalletKeyRequest) =>
      dataOf(createWalletKey(wallet.id, input)),
    // The secret is only for the dialog that shows it once.
    ({ key: _secret, ...created }) => put<WalletKey>(created),
  );
export function useChangeKey(wallet: Wallet) {
  const { actorId, edit, refresh } = useCache();
  const list = () => keyKeys.list(actorId(), wallet.id);
  return useMutation({
    mutationFn: ({ id, canRefund }: { id: string; canRefund: boolean }) =>
      dataOf(updateWalletKey(wallet.id, id, { can_refund: canRefund })),
    // The switch stays where the person put it while the API answers.
    onMutate: ({ id, canRefund }) =>
      edit(list(), patch<WalletKey>(id, { can_refund: canRefund })),
    onSuccess: (key) => edit(list(), put(key)),
    onError: () => refresh(list()),
  });
}
export const useRevokeKey = (wallet: Wallet) =>
  useChange(
    wallet,
    (id: string) => done(revokeWalletKey(wallet.id, id)),
    (_, id) => patch<WalletKey>(id, { revoked_at: new Date().toISOString() }),
  );

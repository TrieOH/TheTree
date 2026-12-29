import { useMutation } from "@trieoh/front-core-solid";
import {
  createWallet,
  previewSandboxSwitch,
  setWalletSandbox,
  updateWalletSettings,
} from "@trieoh/payssage-api";
import type {
  CreateWalletRequest,
  UpdateWalletSettingsRequest,
  Wallet,
} from "@trieoh/payssage-api/schemas";
import { dataOf, done, type Signal } from "@/shared/lib/api-response";
import { patch, put } from "@/shared/lib/cached-list";
import { walletKeys } from "@/shared/lib/query-keys";
import { useCache } from "@/shared/lib/use-cache";

const listOf = (
  actorId: string | undefined,
  { organization_id: org }: Pick<Wallet, "organization_id">,
) => walletKeys.list(actorId, org ?? undefined);

export function useCreateWallet() {
  const { actorId, edit } = useCache();
  return useMutation({
    mutationFn: (input: CreateWalletRequest) => dataOf(createWallet(input)),
    onSuccess: (wallet) => edit(listOf(actorId(), wallet), put(wallet)),
  });
}

export function useSaveSettings(walletId: string) {
  const { actorId, edit } = useCache();
  return useMutation({
    mutationFn: (input: UpdateWalletSettingsRequest) =>
      dataOf(updateWalletSettings(walletId, input)),
    onSuccess: (wallet) => edit(listOf(actorId(), wallet), put(wallet)),
  });
}

/** What would happen on the other side, asked for every time it is opened. */
export const sandboxPreviewQuery = (walletId: string) => ({
  queryKey: walletKeys.sandboxPreview(walletId),
  staleTime: 0,
  gcTime: 0,
  queryFn: ({ signal }: Signal) =>
    dataOf(previewSandboxSwitch(walletId, { signal })),
});
export function useSwitchSandbox(wallet: Wallet) {
  const { actorId, edit } = useCache();
  return useMutation({
    mutationFn: (sandbox: boolean) =>
      done(setWalletSandbox(wallet.id, { sandbox })),
    // What depends on the side has it in its key, so it follows by itself.
    onSuccess: (_, sandbox) =>
      edit(listOf(actorId(), wallet), patch<Wallet>(wallet.id, { sandbox })),
  });
}

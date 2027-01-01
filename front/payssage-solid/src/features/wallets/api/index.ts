import { useMutation, useQueryClient } from "@trieoh/front-core-solid";
import type { Wallet } from "@trieoh/payssage-api/schemas";
import { useCreateWalletForm, useUpdateWalletSettingsForm } from "@gen/forms";
import {
  change,
  previewSandboxSwitchQuery,
  setWalletSandboxMutation,
} from "@gen/queries";
import { walletsQuery } from "@/features/admin/api/workspace";
import { patch, put } from "@/shared/lib/cached-list";
import { formErrors } from "@/shared/lib/forms";
import { auditLog, everyTime } from "@/shared/lib/queries";

/** The list a wallet is in. */
const listOf = ({ organization_id: org }: Pick<Wallet, "organization_id">) =>
  walletsQuery(org ?? undefined);

/** A new wallet of the person, or of an organization. */
export const useWalletForm = (org: string | undefined, onCreated: () => void) =>
  useCreateWalletForm(() => ({ organization_id: org }), {
    refresh: auditLog,
    update: (_, wallet) => [change(listOf(wallet), put(wallet))],
    errors: formErrors("Não foi possível criar a carteira. Tente novamente.", {
      "insufficient-role":
        "Você não tem permissão para criar carteiras nesta organização.",
    }),
    about: { "personal-wallet-taken": "name" },
    onSuccess: onCreated,
  });

export const useSettingsForm = (
  wallet: () => Wallet,
  on: { saved: () => void; failed: (error: unknown) => void },
) =>
  useUpdateWalletSettingsForm(wallet, {
    refresh: auditLog,
    update: (_, saved) => [change(listOf(saved), put(saved))],
    about: { "personal-wallet-taken": "name" },
    onSuccess: on.saved,
    onError: on.failed,
  });

/** What would happen on the other side. */
export const sandboxPreviewQuery = (walletId: string) => ({
  ...previewSandboxSwitchQuery(walletId),
  ...everyTime,
});
export function useSwitchSandbox(wallet: Wallet) {
  const { mutationFn } = setWalletSandboxMutation(useQueryClient(), {
    // What depends on the side has it in its key, so it follows by itself.
    update: ({ data }) => [change(listOf(wallet), patch(wallet.id, data))],
  });
  return useMutation({
    mutationFn: (sandbox: boolean) =>
      mutationFn({ walletId: wallet.id, data: { sandbox } }),
  });
}

import { useMutation } from "@trieoh/front-core-solid";
import type { Wallet } from "@trieoh/payssage-api/schemas";
import { useCreateWalletForm, useUpdateWalletSettingsForm } from "@gen/forms";
import {
  previewSandboxSwitchQuery,
  setWalletSandboxMutation,
} from "@gen/queries";
import { walletsQuery } from "@/features/admin/api/workspace";
import { patch, put } from "@/shared/lib/cached-list";
import { formErrors } from "@/shared/lib/forms";
import { auditLog, everyTime, send } from "@/shared/lib/queries";
import { useCache } from "@/shared/lib/use-cache";

/** The list a wallet is in. */
const listOf = ({ organization_id: org }: Pick<Wallet, "organization_id">) =>
  walletsQuery(org ?? undefined);

/** A new wallet of the person, or of an organization. */
export function useWalletForm(org: string | undefined, onCreated: () => void) {
  const { edit } = useCache();
  return useCreateWalletForm(() => ({ organization_id: org }), {
    refresh: auditLog,
    errors: formErrors("Não foi possível criar a carteira. Tente novamente.", {
      "insufficient-role":
        "Você não tem permissão para criar carteiras nesta organização.",
    }),
    about: { "personal-wallet-taken": "name" },
    onSuccess: async (wallet) => {
      await edit(listOf(wallet), put(wallet));
      onCreated();
    },
  });
}

export function useSettingsForm(
  wallet: () => Wallet,
  on: { saved: () => void; failed: (error: unknown) => void },
) {
  const { edit } = useCache();
  return useUpdateWalletSettingsForm(
    // No deadline is typed as 0.
    () => ({
      ...wallet(),
      default_deadline_minutes: wallet().default_deadline_minutes ?? 0,
    }),
    {
      refresh: auditLog,
      about: { "personal-wallet-taken": "name" },
      onSuccess: async (saved) => {
        await edit(listOf(saved), put(saved));
        on.saved();
      },
      onError: on.failed,
    },
  );
}

/** What would happen on the other side. */
export const sandboxPreviewQuery = (walletId: string) => ({
  ...previewSandboxSwitchQuery(walletId),
  ...everyTime,
});
export function useSwitchSandbox(wallet: Wallet) {
  const { edit } = useCache();
  return useMutation({
    mutationFn: (sandbox: boolean) =>
      send(setWalletSandboxMutation, {
        walletId: wallet.id,
        data: { sandbox },
      }),
    // What depends on the side has it in its key, so it follows by itself.
    onSuccess: (_, sandbox) =>
      edit(listOf(wallet), patch(wallet.id, { sandbox })),
  });
}

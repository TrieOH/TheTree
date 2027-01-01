import type {
  Collector,
  CreateCollectorRequest,
  Wallet,
} from "@trieoh/payssage-api/schemas";
import {
  useCreateCollectorForm,
  useUpdateCollectorForm,
  type Form,
} from "@gen/forms";
import {
  change,
  enableCollectorMutation,
  listCollectorsQuery,
  listWalletSellersQuery,
  previewCollectorQuery,
} from "@gen/queries";
import {
  useMutation,
  useQuery,
  useQueryClient,
} from "@trieoh/front-core-solid";
import { put } from "@/shared/lib/cached-list";
import { auditLog, everyTime } from "@/shared/lib/queries";
import { useRefresh } from "@/shared/lib/use-refresh";

export const useCollectors = (wallet: Wallet) =>
  useQuery(() => listCollectorsQuery(wallet.id));
/** What turning it on would do to who sells and to the open payments. */
export const useCollectorPreview = (id: string) =>
  useQuery({ ...previewCollectorQuery(id), ...everyTime });

/** Adds an app, or changes the one it is given. */
export function useCollectorForm(
  wallet: Wallet,
  collector: Collector | undefined,
  /** The one to start with, when there is nothing to choose. */
  provider: () => string | undefined,
  onSaved: (collector: Collector) => void,
) {
  const refresh = useRefresh();
  const options = {
    refresh: auditLog,
    update: (_: unknown, saved: Collector) => [
      change(listCollectorsQuery(wallet.id), put(saved)),
    ],
    onSuccess: (saved: Collector) => {
      // The first one starts on, and that decides who is connected.
      if (!collector && saved.enabled) void refresh(listWalletSellersQuery);
      onSaved(saved);
    },
  };
  // Both have the fields the dialog shows. The API never says the secrets
  // again, so they start empty, and one that stays empty isn't sent.
  return collector
    ? (useUpdateCollectorForm(
        () => ({
          id: collector.id,
          name: collector.name,
          public_key: collector.public_key,
        }),
        options,
      ) as unknown as Form<CreateCollectorRequest>)
    : useCreateCollectorForm(
        () => ({ walletId: wallet.id, provider: provider() }),
        options,
      );
}
/** Only one is on at a time, and it decides who is connected. */
export function useEnableCollector(collectorId: string) {
  const { mutationFn } = enableCollectorMutation(useQueryClient(), {
    refresh: [listWalletSellersQuery],
    update: (_, enabled) => [
      change(listCollectorsQuery(enabled.wallet_id), (apps) =>
        apps.map((app) =>
          app.id === enabled.id ? enabled : { ...app, enabled: false },
        ),
      ),
    ],
  });
  return useMutation({ mutationFn: () => mutationFn({ collectorId }) });
}

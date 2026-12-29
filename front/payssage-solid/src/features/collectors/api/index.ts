import type {
  Collector,
  CreateCollectorRequest,
  UpdateCollectorRequest,
  Wallet,
} from "@trieoh/payssage-api/schemas";
import {
  createCollectorMutation,
  enableCollectorMutation,
  listCollectorsQuery,
  listWalletSellersQuery,
  previewCollectorQuery,
  updateCollectorMutation,
} from "@gen/queries";
import { useMutation, useQuery } from "@trieoh/front-core-solid";
import { put } from "@/shared/lib/cached-list";
import { everyTime, send } from "@/shared/lib/queries";
import { useCache } from "@/shared/lib/use-cache";

export const useCollectors = (wallet: Wallet) =>
  useQuery(() => listCollectorsQuery(wallet.id));
/** What turning it on would do to who sells and to the open payments. */
export const useCollectorPreview = (id: string) =>
  useQuery({ ...previewCollectorQuery(id), ...everyTime });

export function useCreateCollector(wallet: Wallet) {
  const { edit, refresh } = useCache();
  return useMutation({
    mutationFn: (data: CreateCollectorRequest) =>
      send(createCollectorMutation, { walletId: wallet.id, data }),
    onSuccess: async (created) => {
      await edit(listCollectorsQuery(wallet.id), put(created));
      // The first one starts on, and that decides who is connected.
      if (created.enabled) void refresh(listWalletSellersQuery);
    },
  });
}
export function useUpdateCollector(id: string) {
  const { edit } = useCache();
  return useMutation({
    mutationFn: (data: UpdateCollectorRequest) =>
      send(updateCollectorMutation, { collectorId: id, data }),
    onSuccess: (saved) =>
      edit(listCollectorsQuery(saved.wallet_id), put(saved)),
  });
}
/** Only one is on at a time, and it decides who is connected. */
export function useEnableCollector(id: string) {
  const { edit, refresh } = useCache();
  return useMutation<Collector, unknown>({
    mutationFn: () => send(enableCollectorMutation, { collectorId: id }),
    onSuccess: async (enabled) => {
      await edit(listCollectorsQuery(enabled.wallet_id), (apps) =>
        apps.map((app) =>
          app.id === id ? enabled : { ...app, enabled: false },
        ),
      );
      void refresh(listWalletSellersQuery);
    },
  });
}

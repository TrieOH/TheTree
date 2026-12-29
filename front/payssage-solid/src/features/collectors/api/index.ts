import {
  createCollector,
  enableCollector,
  listCollectors,
  previewCollector,
  updateCollector,
} from "@trieoh/payssage-api";
import type {
  Collector,
  CreateCollectorRequest,
  UpdateCollectorRequest,
  Wallet,
} from "@trieoh/payssage-api/schemas";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useMutation, useQuery } from "@trieoh/front-core-solid";
import { dataOf, itemsOf, type Signal } from "@/shared/lib/api-response";
import { put } from "@/shared/lib/cached-list";
import {
  collectorKeys,
  previewKeys,
  sellerKeys,
} from "@/shared/lib/query-keys";
import { useCache } from "@/shared/lib/use-cache";

export const collectorsQuery = (
  actorId: string | undefined,
  wallet: Wallet,
) => ({
  queryKey: collectorKeys.list(actorId, wallet.id),
  queryFn: ({ signal }: Signal) =>
    itemsOf(listCollectors(wallet.id, { signal })),
});
export function useCollectors(wallet: Wallet) {
  const { auth } = useAuth();
  return useQuery(() => collectorsQuery(auth.profile()?.id, wallet));
}
/** What turning it on would do to who sells and to the open payments. */
export const useCollectorPreview = (id: string) =>
  useQuery({
    queryKey: previewKeys.collector(id),
    staleTime: 0,
    gcTime: 0,
    queryFn: ({ signal }: Signal) => dataOf(previewCollector(id, { signal })),
  });

export function useCreateCollector(wallet: Wallet) {
  const { actorId, edit, refresh } = useCache();
  return useMutation({
    mutationFn: (input: CreateCollectorRequest) =>
      dataOf(createCollector(wallet.id, input)),
    onSuccess: async (created) => {
      await edit(collectorKeys.list(actorId(), wallet.id), put(created));
      // The first one starts on, and that decides who is connected.
      if (created.enabled) void refresh(sellerKeys.all);
    },
  });
}
export function useUpdateCollector(id: string) {
  const { actorId, edit } = useCache();
  return useMutation({
    mutationFn: (input: UpdateCollectorRequest) =>
      dataOf(updateCollector(id, input)),
    onSuccess: (saved) =>
      edit(collectorKeys.list(actorId(), saved.wallet_id), put(saved)),
  });
}
/** Only one is on at a time, and it decides who is connected. */
export function useEnableCollector(id: string) {
  const { actorId, edit, refresh } = useCache();
  return useMutation<Collector, unknown>({
    mutationFn: () => dataOf(enableCollector(id)),
    onSuccess: async (enabled) => {
      await edit<Collector>(
        collectorKeys.list(actorId(), enabled.wallet_id),
        (apps) =>
          apps.map((app) =>
            app.id === id ? enabled : { ...app, enabled: false },
          ),
      );
      void refresh(sellerKeys.all);
    },
  });
}

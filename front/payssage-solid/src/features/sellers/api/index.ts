import {
  connectProvider,
  exportSellers,
  listProviders,
  listWalletSellers,
  reportSellers,
  revokeProvider,
  updateWalletSeller,
} from "@trieoh/payssage-api";
import type {
  ReportSellersParams,
  Seller,
  Wallet,
} from "@trieoh/payssage-api/schemas";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useMutation, useQuery } from "@trieoh/front-core-solid";
import { dataOf, done, itemsOf, type Signal } from "@/shared/lib/api-response";
import { patch } from "@/shared/lib/cached-list";
import { LIVE } from "@/shared/lib/query-client";
import {
  providerKeys,
  sellerKeys,
  transactionKeys,
} from "@/shared/lib/query-keys";
import { useCache } from "@/shared/lib/use-cache";

type Range = Pick<ReportSellersParams, "since" | "until">;

export const sellersQuery = (actorId: string | undefined, wallet: Wallet) => ({
  queryKey: sellerKeys.list(actorId, wallet.id, wallet.sandbox),
  staleTime: LIVE,
  queryFn: ({ signal }: Signal) =>
    itemsOf(listWalletSellers(wallet.id, undefined, { signal })),
});
export function sellerReportQuery(
  actorId: string | undefined,
  wallet: Wallet,
  { since, until }: Range,
) {
  const params = { since, until, sandbox: wallet.sandbox };
  return {
    queryKey: sellerKeys.report(actorId, wallet.id, params),
    staleTime: LIVE,
    queryFn: ({ signal }: Signal) =>
      itemsOf(reportSellers(wallet.id, params, { signal })),
  };
}
export const providersQuery = {
  queryKey: providerKeys.all,
  staleTime: Infinity,
  queryFn: ({ signal }: Signal) => itemsOf(listProviders({ signal })),
};

export function useSellers(wallet: Wallet) {
  const { auth } = useAuth();
  return useQuery(() => sellersQuery(auth.profile()?.id, wallet));
}
export function useSellerReport(
  wallet: Wallet,
  range: () => Range,
  allowed: () => boolean,
) {
  const { auth } = useAuth();
  return useQuery(() => ({
    ...sellerReportQuery(auth.profile()?.id, wallet, range()),
    enabled: allowed(),
  }));
}

export const sellersFile = (wallet: Wallet, { since, until }: Range) =>
  dataOf(exportSellers(wallet.id, { since, until, sandbox: wallet.sandbox }));

/** Where to send the person, who approves it on the provider's own site. */
export const connectUrl = (
  provider: string,
  wallet: Wallet,
  sellerId?: string,
) =>
  dataOf(
    connectProvider(provider, {
      flow: "seller",
      wallet_id: wallet.id,
      seller_id: sellerId,
      final_redirect_url: window.location.href,
    }),
  );

export function usePauseSeller(wallet: Wallet) {
  const { actorId, edit } = useCache();
  return useMutation({
    mutationFn: ({ id, paused }: Pick<Seller, "id" | "paused">) =>
      done(updateWalletSeller(wallet.id, id, { paused })),
    onSuccess: (_, { id, paused }) =>
      edit(
        sellerKeys.list(actorId(), wallet.id, wallet.sandbox),
        patch<Seller>(id, { paused }),
      ),
  });
}
export function useDisconnectSeller() {
  const { refresh } = useCache();
  return useMutation({
    mutationFn: ({ id, provider }: Pick<Seller, "id" | "provider">) =>
      done(revokeProvider(provider, { flow: "seller", id })),
    // Their open payments are cancelled first, even when it then fails.
    onSettled: () => {
      void refresh(sellerKeys.all, transactionKeys.all);
    },
  });
}

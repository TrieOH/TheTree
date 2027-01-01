import {
  change,
  connectProviderMutation,
  exportSellersQuery,
  getIntentQuery,
  listProvidersQuery,
  listWalletSellersQuery,
  reportSellersQuery,
  revokeProviderMutation,
  updateWalletSellerMutation,
} from "@gen/queries";
import type {
  ReportSellersParams,
  Seller,
  Wallet,
} from "@trieoh/payssage-api/schemas";
import {
  useMutation,
  useQuery,
  useQueryClient,
} from "@trieoh/front-core-solid";
import { patch } from "@/shared/lib/cached-list";
import { featureOf, send } from "@/shared/lib/queries";
import { LIVE } from "@/shared/lib/query-client";
import { useRefresh } from "@/shared/lib/use-refresh";

type Range = Pick<ReportSellersParams, "since" | "until">;

export function sellersQuery(wallet: Wallet) {
  const sellers = listWalletSellersQuery(wallet.id);
  return {
    ...sellers,
    // The API answers for the side the wallet is on, without being asked.
    queryKey: [...sellers.queryKey, wallet.sandbox],
    staleTime: LIVE,
  };
}
/** What each one sold. */
export const sellerReportQuery = (
  { id, sandbox }: Wallet,
  { since, until }: Range,
) => ({
  ...reportSellersQuery(id, { since, until, sandbox }),
  staleTime: LIVE,
});
export const providersQuery = { ...listProvidersQuery(), staleTime: Infinity };

export const useSellers = (wallet: Wallet) =>
  useQuery(() => sellersQuery(wallet));
export const useSellerReport = (
  wallet: Wallet,
  range: () => Range,
  allowed: () => boolean,
) =>
  useQuery(() => ({
    ...sellerReportQuery(wallet, range()),
    enabled: allowed(),
  }));

export const sellersFile = ({ id, sandbox }: Wallet, { since, until }: Range) =>
  exportSellersQuery(id, { since, until, sandbox }).queryFn();

/** Where to send the person, who approves it on the provider's own site. */
export const connectUrl = (
  provider: string,
  wallet: Wallet,
  sellerId?: string,
) =>
  send(connectProviderMutation, {
    provider,
    data: {
      flow: "seller",
      wallet_id: wallet.id,
      seller_id: sellerId,
      final_redirect_url: window.location.href,
    },
  });

export function usePauseSeller(wallet: Wallet) {
  const { mutationFn } = updateWalletSellerMutation(useQueryClient(), {
    update: ({ sellerId, data }) => [
      change(sellersQuery(wallet), patch(sellerId, data)),
    ],
  });
  return useMutation({
    mutationFn: ({ id, paused }: Pick<Seller, "id" | "paused">) =>
      mutationFn({
        walletId: wallet.id,
        sellerId: id,
        data: { paused },
      }),
  });
}
export function useDisconnectSeller() {
  const refresh = useRefresh();
  return useMutation({
    mutationFn: ({ id, provider }: Pick<Seller, "id" | "provider">) =>
      send(revokeProviderMutation, { provider, data: { flow: "seller", id } }),
    // Their open payments are cancelled first, even when it then fails.
    onSettled: () => {
      void refresh(listWalletSellersQuery, featureOf(getIntentQuery));
    },
  });
}

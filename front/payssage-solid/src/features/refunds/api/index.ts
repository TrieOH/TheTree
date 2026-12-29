import { listWalletDisputes, listWalletRefunds } from "@trieoh/payssage-api";
import type {
  DisputeStatus,
  Refund,
  RefundStatus,
  Wallet,
} from "@trieoh/payssage-api/schemas";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { dataOf, type Signal } from "@/shared/lib/api-response";
import { usePagedQuery } from "@/shared/lib/paged-query";
import { LIVE, SOON } from "@/shared/lib/query-client";
import { disputeKeys, refundKeys } from "@/shared/lib/query-keys";

const LIMIT = 20;
/** Whose payments they are of, and of what. */
export interface Party {
  seller_id?: string;
  group_id?: string;
}
export type RefundFilters = Party & { status?: RefundStatus };
export type DisputeFilters = Party & { status?: DisputeStatus };

export function refundsQuery(
  actorId: string | undefined,
  wallet: Wallet,
  { status, ...party }: RefundFilters = {},
  cursor?: string,
) {
  const params = {
    ...party,
    sandbox: wallet.sandbox,
    status,
    cursor,
    limit: LIMIT,
  };
  return {
    queryKey: refundKeys.list(actorId, wallet.id, params),
    staleTime: LIVE,
    queryFn: ({ signal }: Signal) =>
      dataOf(listWalletRefunds(wallet.id, params, { signal })),
  };
}
export function disputesQuery(
  actorId: string | undefined,
  wallet: Wallet,
  { status, ...party }: DisputeFilters = {},
  cursor?: string,
) {
  const params = {
    ...party,
    sandbox: wallet.sandbox,
    status,
    cursor,
    limit: LIMIT,
  };
  return {
    queryKey: disputeKeys.list(actorId, wallet.id, params),
    staleTime: LIVE,
    queryFn: ({ signal }: Signal) =>
      dataOf(listWalletDisputes(wallet.id, params, { signal })),
  };
}
export function useRefunds(wallet: Wallet, filters: () => RefundFilters) {
  const { auth } = useAuth();
  return usePagedQuery<Refund>((cursor) => ({
    ...refundsQuery(auth.profile()?.id, wallet, filters(), cursor),
    // The provider may be sending one back right now.
    refetchInterval: (query) =>
      query.state.data?.items.some(({ status }) => status === "pending")
        ? SOON
        : false,
  }));
}
export function useDisputes(wallet: Wallet, filters: () => DisputeFilters) {
  const { auth } = useAuth();
  return usePagedQuery((cursor) =>
    disputesQuery(auth.profile()?.id, wallet, filters(), cursor),
  );
}

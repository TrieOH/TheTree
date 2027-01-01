import { listWalletDisputesQuery, listWalletRefundsQuery } from "@gen/queries";
import type {
  DisputeStatus,
  Refund,
  RefundStatus,
  Wallet,
} from "@trieoh/payssage-api/schemas";
import { usePagedQuery } from "@trieoh/front-core-solid";
import { LIVE, SOON } from "@/shared/lib/query-client";

const LIMIT = 20;
/** Whose payments they are of, and of what. */
export interface Party {
  seller_id?: string;
  group_id?: string;
}
export type RefundFilters = Party & { status?: RefundStatus };
export type DisputeFilters = Party & { status?: DisputeStatus };

export const refundsQuery = (
  { id, sandbox }: Wallet,
  filters: RefundFilters = {},
  cursor?: string,
) => ({
  ...listWalletRefundsQuery(id, { ...filters, sandbox, cursor, limit: LIMIT }),
  staleTime: LIVE,
});
export const disputesQuery = (
  { id, sandbox }: Wallet,
  filters: DisputeFilters = {},
  cursor?: string,
) => ({
  ...listWalletDisputesQuery(id, { ...filters, sandbox, cursor, limit: LIMIT }),
  staleTime: LIVE,
});
export const useRefunds = (wallet: Wallet, filters: () => RefundFilters) =>
  usePagedQuery<Refund>((cursor) => ({
    ...refundsQuery(wallet, filters(), cursor),
    // The provider may be sending one back right now.
    refetchInterval: (query) =>
      query.state.data?.items.some(({ status }) => status === "pending")
        ? SOON
        : false,
  }));
export const useDisputes = (wallet: Wallet, filters: () => DisputeFilters) =>
  usePagedQuery((cursor) => disputesQuery(wallet, filters(), cursor));

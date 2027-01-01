import { createSchema, Schema } from "@trieoh/front-core-solid/effect-schema";
import type { Seller, SellerReport } from "@trieoh/payssage-api/schemas";
import { periodSearch } from "@/features/transactions/model/period-search";
import { keysOf } from "@/shared/lib/keys-of";
import { choice } from "@/shared/lib/search-choice";

export const sellerStates = {
  connected: { label: "Conectado", tone: "good" },
  paused: { label: "Pausado", tone: "off" },
  pending: { label: "Cadastro pendente", tone: "moving" },
  lost: { label: "Precisa conectar", tone: "bad" },
} as const;
export type SellerState = keyof typeof sellerStates;
export const sellerStateNames: Record<SellerState, string> = {
  connected: sellerStates.connected.label,
  paused: sellerStates.paused.label,
  pending: sellerStates.pending.label,
  lost: sellerStates.lost.label,
};

export const sellerSearch = createSchema(
  Schema.Struct({
    ...periodSearch,
    state: choice(keysOf(sellerStates)),
  }),
);

/** Whether money can be taken for them now, and why not. */
export function sellerStateOf(
  seller: Pick<Seller, "connected" | "ready" | "paused" | "revoked_at">,
): SellerState {
  if (seller.connected) return seller.paused ? "paused" : "connected";
  return !seller.ready && !seller.revoked_at ? "pending" : "lost";
}

/** One line per seller and currency, and one for who sold nothing. */
export function sellerRows(
  sellers: readonly Seller[],
  report: readonly SellerReport[] = [],
) {
  return sellers
    .flatMap((seller) => {
      const sales = report.filter((row) => row.seller_id === seller.id);
      return (sales.length ? sales : [undefined]).map((row) => ({
        id: seller.id + (row?.currency ?? ""),
        seller,
        report: row,
        // What the list can be sorted by.
        sales: row?.sales_cents ?? 0,
        net: row?.net_cents ?? 0,
        refunds: row?.refund_rate ?? 0,
        disputes: row?.dispute_rate ?? 0,
        created: seller.created_at,
      }));
    })
    .toSorted((a, b) => b.sales - a.sales);
}
export type SellerRow = ReturnType<typeof sellerRows>[number];

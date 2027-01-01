import type { Intent, Item, RefundItem } from "@trieoh/payssage-api/schemas";

export type RefundKind = "all" | "amount" | "items";

export const refundable = (
  payment: Pick<Intent, "amount_cents" | "refunded_cents" | "status">,
) =>
  payment.status === "succeeded"
    ? Math.max(0, payment.amount_cents - payment.refunded_cents)
    : 0;

export interface RefundableItem {
  id: string;
  name: string;
  price: number;
  left: number;
}
/** What of the order wasn't refunded yet. */
export const itemsLeft = (items: readonly Item[] = []): RefundableItem[] =>
  items.flatMap((item) => {
    const left = item.quantity - (item.refunded_quantity ?? 0);
    return item.id && left > 0
      ? [{ id: item.id, name: item.name, price: item.unit_price_cents, left }]
      : [];
  });

export function chosenItems(
  quantities: Record<string, number>,
  items: readonly RefundableItem[],
) {
  const chosen: RefundItem[] = [];
  let cents = 0;
  for (const { id, price, left } of items) {
    const quantity = Math.min(left, quantities[id] ?? 0);
    if (quantity < 1) continue;
    chosen.push({ item_id: id, quantity });
    cents += quantity * price;
  }
  return { chosen, cents };
}

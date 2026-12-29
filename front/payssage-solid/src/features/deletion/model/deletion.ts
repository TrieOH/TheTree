import type { Deletion } from "@trieoh/payssage-api/schemas";
import { countText } from "@/shared/lib/text";

export type Deletable = "wallet" | "organization";

const KEPT_FOR = 30 * 24 * 60 * 60 * 1000;
/** When a deleted one can't be restored any more. */
export const erasedAt = (deletedAt: string) =>
  new Date(Date.parse(deletedAt) + KEPT_FOR).toISOString();

export const listText = (parts: readonly string[]) =>
  new Intl.ListFormat("pt-BR").format(parts);

/** What has to finish before it can be deleted. Nothing when nothing has to. */
export function deletionBlock({
  open_payments: payments,
  open_refunds: refunds,
}: Pick<Deletion, "open_payments" | "open_refunds">) {
  const waiting = [
    payments &&
      countText(payments, "pagamento em aberto", "pagamentos em aberto"),
    refunds &&
      countText(refunds, "devolução em andamento", "devoluções em andamento"),
  ].filter((part) => typeof part === "string");
  return waiting.length ? listText(waiting) : undefined;
}

/** What goes with it, or nothing when it is empty. */
export function deletionContents(
  {
    wallets,
    payments,
    sellers,
  }: Pick<Deletion, "wallets" | "payments" | "sellers">,
  kind: Deletable,
) {
  const inside = [
    kind === "organization" &&
      wallets > 0 &&
      countText(wallets, "carteira", "carteiras"),
    payments > 0 && countText(payments, "pagamento", "pagamentos"),
    sellers > 0 && countText(sellers, "vendedor", "vendedores"),
  ].filter((part) => typeof part === "string");
  return inside.length ? listText(inside) : undefined;
}

import type {
  Dispute,
  Seller,
  WebhookEndpoint,
} from "@trieoh/payssage-api/schemas";
import {
  sellerStateOf,
  type SellerState,
} from "@/features/sellers/model/seller";
import { dateText } from "@/shared/lib/dates";
import { countText } from "@/shared/lib/text";

export interface Attention {
  id: string;
  title: string;
  detail: string;
  link:
    | { to: "/admin/refunds"; search: { view: string; status: string } }
    | { to: "/admin/sellers"; search: object }
    | { to: "/admin/webhooks"; search: { endpoint: string } };
}
/** What is waiting for someone, with what has a deadline first. */
export function attentionList(found: {
  disputes: readonly Pick<Dispute, "respond_by">[];
  /** There are more disputes than the ones here. */
  moreDisputes: boolean;
  sellers: readonly Seller[];
  /** The last thing sent to each of these didn't arrive. */
  failing: readonly Pick<WebhookEndpoint, "id" | "name">[];
}): Attention[] {
  const items: Attention[] = [];
  const { disputes, sellers, failing } = found;
  if (disputes.length) {
    const [first] = disputes
      .flatMap(({ respond_by }) => respond_by ?? [])
      .toSorted();
    items.push({
      id: "disputes",
      title: found.moreDisputes
        ? `Mais de ${disputes.length} disputas abertas`
        : countText(disputes.length, "disputa aberta", "disputas abertas"),
      detail: first
        ? `Responda no provedor até ${dateText(first)}`
        : "Responda no site do provedor",
      link: {
        to: "/admin/refunds",
        search: { view: "disputes", status: "opened" },
      },
    });
  }
  const lost = sellers.filter((seller) => sellerStateOf(seller) === "lost");
  if (lost.length)
    items.push({
      id: "sellers",
      title: countText(
        lost.length,
        "vendedor precisa conectar",
        "vendedores precisam conectar",
      ),
      detail: `Os pagamentos para ${lost.length === 1 ? "ele" : "eles"} são recusados`,
      link: {
        to: "/admin/sellers",
        search: { state: "lost" satisfies SellerState },
      },
    });
  for (const endpoint of failing)
    items.push({
      id: endpoint.id,
      title: `${endpoint.name} não recebe os eventos`,
      detail: "A última entrega falhou",
      link: { to: "/admin/webhooks", search: { endpoint: endpoint.id } },
    });
  return items;
}

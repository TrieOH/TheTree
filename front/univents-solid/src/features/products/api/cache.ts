import type { QueryClient } from "@tanstack/query-core";
import { eventKeys } from "@/features/events/api/query-keys";
import { ticketKeys } from "@/features/tickets/api/query-keys";
import type { StorePageData } from "./index";
import { productKeys } from "./query-keys";

type StoreChange =
  | { kind: "product"; editionId: string; productId?: string }
  | { kind: "variant"; editionId: string; productId: string }
  | { kind: "ticket"; editionId: string };

export function invalidateStore(client: QueryClient, change: StoreChange) {
  const { editionId } = change;
  // Mark dependencies stale before the page queries can read them again.
  const invalidate = (queryKey: readonly unknown[]) => {
    void client.invalidateQueries({ queryKey });
  };
  if (change.kind === "ticket") {
    invalidate(ticketKeys.byEdition(editionId));
  } else if (change.kind === "variant") {
    invalidate(productKeys.variants(change.productId));
  } else {
    invalidate(productKeys.byEdition(editionId));
    if (change.productId) {
      invalidate(productKeys.detail(change.productId));
      invalidate(productKeys.variants(change.productId));
    }
  }
  invalidate(productKeys.stock(editionId));
  invalidate(eventKeys.catalogByEdition(editionId));
  void client.invalidateQueries({
    queryKey: productKeys.storePages(),
    predicate: (query) => {
      // A URL without an edition selects one when the page loads.
      const page = client.getQueryData<StorePageData>(query.queryKey);
      return !page?.edition || page.edition.id === editionId;
    },
  });
}

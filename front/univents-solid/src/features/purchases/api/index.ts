import {
  getCheckoutQuery,
  getWsTokenQuery,
  listEditionPurchasesQuery,
  listMyPurchasesQuery,
} from "@gen/queries";
import { selectPublicEdition } from "@/features/editions/model/public-edition";
import type { QueryClient } from "@tanstack/query-core";
import { allPublicEditionsQueryOptions } from "@/features/editions/api";
import { publicEventBySlugQueryOptions } from "@/features/events/api";
import type { EventI } from "@/features/events/model";
import type { EditionI } from "@/features/editions/model";
import { myTicketQueryOptions } from "@/features/tickets/api";
import type { Purchase, MyTicket } from "@trieoh/univents-api/schemas";
import { degradeTo } from "@/shared/lib/degrade";
import { resolvePurchaseCatalog } from "./purchase-catalog";
import { purchaseKeys } from "./query-keys";

export const myPurchasesQueryOptions = () => listMyPurchasesQuery();

export const checkoutQueryOptions = (purchaseId: string) =>
  getCheckoutQuery(purchaseId);

export const editionPurchasesQueryOptions = (editionId: string) =>
  listEditionPurchasesQuery(editionId);

export type CheckoutPageData = {
  event: EventI;
  edition: EditionI;
  heldTicket: MyTicket | null;
};

export const checkoutPageQueryOptions = (slug: string, editionId?: string) => ({
  queryKey: [...purchaseKeys.page(slug, true), editionId ?? null],
  queryFn: async ({ client }: { client: QueryClient }): Promise<CheckoutPageData | null> => {
    const event = await client.query(publicEventBySlugQueryOptions(slug));
    if (!event) return null;
    const editions = await client.query(allPublicEditionsQueryOptions(event.id));
    const edition = selectPublicEdition(editions, editionId);
    if (!edition) return null;
    // Only drives a "you already hold a ticket" warning, and goes through the
    // session: it must not stop the checkout from opening.
    const heldTicket = await degradeTo(client.query(myTicketQueryOptions(edition.id)), null);
    return { event, edition, heldTicket };
  },
});

export const purchaseCatalogQueryOptions = (purchase: Purchase) => ({
  queryKey: purchaseKeys.catalog(purchase.purchase_id),
  queryFn: ({ client }: { client: QueryClient }) =>
    resolvePurchaseCatalog(client, purchase),
});

export const purchaseWsToken = (purchaseId: string) =>
  getWsTokenQuery({ purchase_id: purchaseId }).queryFn();

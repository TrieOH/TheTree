import { selectPublicEdition } from "@/features/editions/model/public-edition";
import { orvalItems } from "@trieoh/api-client";
import {
  listEditionProducts,
  listEditionStoreStock,
  listProductVariants,
} from "@trieoh/univents-api";
import type {
  Product,
  ProductVariant,
  StoreStockItem,
  TicketType,
  MyTicket,
} from "@trieoh/univents-api/schemas";
import { productKeys } from "./query-keys";
import { degradeTo } from "@/shared/lib/degrade";
import type { QueryClient } from "@tanstack/query-core";
import { allPublicEditionsQueryOptions } from "@/features/editions/api";
import { publicEventBySlugQueryOptions } from "@/features/events/api";
import type { EventI } from "@/features/events/model";
import type { EditionI } from "@/features/editions/model";
import { myTicketQueryOptions, ticketsQueryOptions } from "@/features/tickets/api";
import type {
  ProductI,
  VariantI,
} from "../model";

export type StorePageData = {
  event: EventI;
  edition: EditionI | null;
  tickets?: TicketType[];
  products?: { product: Product; variants: ProductVariant[] }[];
  stock?: StoreStockItem[];
  heldTicket?: MyTicket | null;
};

export const productsQueryOptions = (editionId: string) => ({
  queryKey: productKeys.byEdition(editionId),
  queryFn: () =>
    listEditionProducts(editionId).then(orvalItems<ProductI>),
});

export const productsByEditionQueryOptions = productsQueryOptions;

export const productVariantsQueryOptions = (productId: string) => ({
  queryKey: productKeys.variants(productId),
  queryFn: () =>
    listProductVariants(productId).then(
      orvalItems<VariantI>,
    ),
});

export async function loadProductsWithVariants(client: QueryClient, editionId: string) {
  const products = await client.query(productsQueryOptions(editionId));
  return Promise.all(
    products.map(async (product) => ({
      product,
      variants: await client.query(productVariantsQueryOptions(product.id)),
    })),
  );
}

export const storeStockQueryOptions = (editionId: string) => ({
  queryKey: productKeys.stock(editionId),
  queryFn: () =>
    listEditionStoreStock(editionId, { public: true }).then(
      orvalItems<StoreStockItem>,
    ),
});

export const storePageQueryOptions = (
  slug: string,
  authenticated: boolean,
  client: QueryClient,
  editionId?: string,
) => ({
  queryKey: [...productKeys.storePage(slug, authenticated), editionId ?? null],
  queryFn: async (): Promise<StorePageData | null> => {
    const event = await client.query(publicEventBySlugQueryOptions(slug));
    if (!event) return null;
    const editions = await client.query(allPublicEditionsQueryOptions(event.id));
    const edition = selectPublicEdition(editions, editionId);
    if (!edition) return { event, edition: null };
    const [tickets, productItems, stock, heldTicket] = await Promise.all([
      client.query(ticketsQueryOptions(edition.id)),
      loadProductsWithVariants(client, edition.id),
      client.query(storeStockQueryOptions(edition.id)),
      authenticated
        ? degradeTo(client.query(myTicketQueryOptions(edition.id)), null)
        : null,
    ]);
    return {
      event,
      edition,
      tickets,
      products: productItems,
      stock,
      heldTicket,
    };
  },
});

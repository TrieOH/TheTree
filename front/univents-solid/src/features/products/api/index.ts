import { Effect } from "effect";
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

export const productsQueryOptions = (editionId: string, options?: { public: boolean }) => ({
  queryKey: productKeys.byEdition(editionId),
  queryFn: ({ signal }: { signal?: AbortSignal } = {}) =>
    listEditionProducts(editionId, { ...options, signal }).then(orvalItems<ProductI>),
});

export const productsByEditionQueryOptions = productsQueryOptions;

export const productVariantsQueryOptions = (productId: string, options?: { public: boolean }) => ({
  queryKey: productKeys.variants(productId),
  queryFn: ({ signal }: { signal?: AbortSignal } = {}) =>
    listProductVariants(productId, { ...options, signal }).then(
      orvalItems<VariantI>,
    ),
});

export async function loadProductsWithVariants(client: QueryClient, editionId: string) {
  const products = await client.query(productsQueryOptions(editionId));
  return Effect.runPromise(
    Effect.forEach(
      products,
      (product) =>
        Effect.tryPromise({
          try: async () => ({
            product,
            variants: await client.query(productVariantsQueryOptions(product.id)),
          }),
          catch: (error) => error,
        }),
      { concurrency: 4 },
    ),
  );
}

export const storeStockQueryOptions = (editionId: string) => ({
  queryKey: productKeys.stock(editionId),
  queryFn: ({ signal }: { signal?: AbortSignal } = {}) =>
    listEditionStoreStock(editionId, { public: true, signal }).then(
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

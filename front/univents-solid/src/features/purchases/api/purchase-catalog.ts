import type { VariantI } from "@/features/products/model";
import { degradeTo } from "@/shared/lib/degrade";
import type { QueryClient } from "@tanstack/query-core";
import {
  occurrenceQueryOptions,
  programsQueryOptions,
} from "@/features/programs/api";
import {
  productsQueryOptions,
  productVariantsQueryOptions,
} from "@/features/products/api";
import { ticketsQueryOptions } from "@/features/tickets/api";

export type PurchaseCatalog = Record<
  string,
  { name?: string; description?: string | null; image?: string | null }
>;

export type PurchaseCatalogItem = {
  item_type: string;
  item_id: string;
};

const UUID_PATTERN =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;

const isUuid = (value: string) => UUID_PATTERN.test(value);

const variantConcurrency = 4;

async function resolveProducts(
  client: QueryClient,
  editionId: string,
  pending: Set<string>,
): Promise<PurchaseCatalog> {
  const catalog: PurchaseCatalog = {};
  if (!pending.size) return catalog;

  const products = await degradeTo(client.query(productsQueryOptions(editionId)), []);
  const preferred: string[] = [];
  const remaining: string[] = [];
  for (const { id } of products) {
    // Cached IDs guide lookup. The query still applies normal freshness rules.
    const { queryKey } = productVariantsQueryOptions(id);
    const cached = client.getQueryData<VariantI[]>(queryKey);
    if (cached?.some((variant) => pending.has(variant.id))) preferred.push(id);
    else remaining.push(id);
  }

  const load = async (id: string) => {
    const variants = await degradeTo(client.query(productVariantsQueryOptions(id)), []);
    for (const variant of variants) {
      if (!pending.delete(variant.id)) continue;
      catalog[`product:${variant.id}`] = {
        name: variant.name,
        description: variant.description,
        image: variant.gallery_urls[0],
      };
    }
  };

  for (const ids of [preferred, remaining]) {
    for (let i = 0; pending.size && i < ids.length; i += variantConcurrency) {
      await Promise.all(ids.slice(i, i + variantConcurrency).map(load));
    }
  }
  return catalog;
}

export async function resolvePurchaseCatalog(
  queryClient: QueryClient,
  purchase: { edition_id: string; items: PurchaseCatalogItem[] },
): Promise<PurchaseCatalog> {
  const { edition_id: editionId } = purchase;
  const items = purchase.items.filter((item) => isUuid(item.item_id));
  const productIds = new Set(
    items.filter((item) => item.item_type === "product").map((item) => item.item_id),
  );
  const products = resolveProducts(queryClient, editionId, productIds);
  const entries = await Promise.all(
    items
      .filter((item) => item.item_type !== "product")
      .map(async (item) => {
        try {
          if (item.item_type === "ticket") {
            const tickets = await queryClient.query(
              ticketsQueryOptions(editionId),
            );
            const ticket = tickets.find(({ id }) => id === item.item_id);
            if (!ticket) return null;

            return [
              `ticket:${item.item_id}`,
              { name: ticket.name, description: ticket.description },
            ] as const;
          }

          const occurrence = await queryClient.query(
            occurrenceQueryOptions(item.item_id),
          );
          const programs = await queryClient.query(
            programsQueryOptions(editionId),
          );
          const program = programs.find((c) => c.id === occurrence.program_id);

          return [
            `program_occurrence:${item.item_id}`,
            {
              name: program?.name,
              description: program?.description,
              image: program?.banner_url,
            },
          ] as const;
        } catch {
          return null;
        }
      }),
  );

  return {
    ...(await products),
    ...Object.fromEntries(entries.filter((entry) => entry !== null)),
  };
}

import { Effect } from "effect";
import {
  productsQueryOptions,
  productVariantsQueryOptions,
  storeStockQueryOptions,
} from "@/features/products/api";
import { availableItem, type CartItem } from "@/features/products/model/cart";
import { ticketsQueryOptions } from "@/features/tickets/api";

function read<T>(query: {
  queryFn: (options: { signal: AbortSignal }) => Promise<T>;
}) {
  return Effect.tryPromise((signal) => query.queryFn({ signal }));
}

const batchSize = 4;

function readVariants(id: string) {
  return read(productVariantsQueryOptions(id, { public: true }));
}

function reviewInventory(editionId: string, items: CartItem[]) {
  return Effect.gen(function* () {
    const lines = items.filter((item) => item.type === "product");
    const known = new Set(lines.map((line) => line.productId));
    const [stock, products, results] = yield* Effect.all(
      [
        read(storeStockQueryOptions(editionId)),
        lines.length
          ? read(productsQueryOptions(editionId, { public: true }))
          : Effect.succeed([]),
        Effect.forEach(
          known,
          (id) => Effect.exit(readVariants(id)).pipe(
            Effect.map((result) => [id, result] as const),
          ),
          { concurrency: batchSize },
        ),
      ],
      { concurrency: "unbounded" },
    );
    const positions = new Map(stock.map((item) => [item.id, item]));
    const eligible = lines.filter((line) => {
      const position = positions.get(line.id);
      return position?.item_type === "product" && position.stock !== 0;
    });
    const requested = new Set(eligible.map((line) => line.productId));
    const catalog = new Map(products.map((product) => [product.id, product]));
    const variants = new Map<string, {
      productId: string;
      name: string;
      price_cents: number;
    }>();
    for (const [id, result] of results) {
      const product = catalog.get(id);
      // Ignore failed requests only for removed or unavailable products.
      if (!product || !requested.has(id)) continue;
      for (const variant of yield* result) {
        variants.set(variant.id, {
          productId: id,
          name: `${product.vendor_code} - ${variant.name}`,
          price_cents: variant.price,
        });
      }
    }
    return { positions, variants };
  });
}

// Bypass the five-minute UI cache both on entry and before submitting a payment.
export async function reviewCart(
  editionId: string,
  items: CartItem[],
  signal?: AbortSignal,
) {
  const [{ positions, variants }, tickets] = await Effect.runPromise(
    Effect.all(
      [
        reviewInventory(editionId, items),
        items.some((item) => item.type === "ticket")
          ? read(ticketsQueryOptions(editionId))
          : Effect.succeed([]),
      ],
      { concurrency: "unbounded" },
    ),
    { signal },
  );
  const ticketById = new Map(tickets.map((ticket) => [ticket.id, ticket]));
  const next: CartItem[] = [];
  let changed = false;
  for (const item of items) {
    const position = positions.get(item.id);
    const variant =
      item.type === "product" ? variants.get(item.id) : undefined;
    if (item.type === "product" && variant?.productId !== item.productId) continue;
    const current = item.type === "ticket" ? ticketById.get(item.id) : variant;
    if (!current || position?.item_type !== item.type) continue;
    const available = availableItem(item, position.stock);
    if (!available) continue;
    const updated =
      current.price_cents !== item.price_cents || current.name !== item.name;
    if (updated || available.quantity !== item.quantity) changed = true;
    next.push(
      updated
        ? { ...available, name: current.name, price_cents: current.price_cents }
        : available,
    );
  }
  return { items: next, changed: changed || next.length !== items.length };
}

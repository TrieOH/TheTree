import { Predicate, Schema } from "effect";
import type { StoreStockItem } from "@trieoh/univents-api/schemas";
import { createSignal } from "solid-js";
import { appLocalStorage } from "@/shared/lib/browser-storage";

const fields = {
  id: Schema.NonEmptyString,
  name: Schema.String,
  price_cents: Schema.Natural,
  quantity: Schema.Int.check(Schema.isGreaterThan(0)),
  stock: Schema.NullOr(Schema.Natural),
};

const cartItemSchema = Schema.Union([
  Schema.Struct({ ...fields, type: Schema.Literal("ticket") }),
  Schema.Struct({
    ...fields,
    type: Schema.Literal("product"),
    productId: Schema.String.check(Schema.isPattern(/^[a-zA-Z0-9_-]+$/)),
  }),
]);

export type CartItem = typeof cartItemSchema.Type;
export type CartInput = {
  [K in CartItem["type"]]: Omit<Extract<CartItem, { type: K }>, "quantity">;
}[CartItem["type"]];
export type Carts = Record<string, CartItem[]>;
const CART_STORAGE_KEY = "univents-cart";
const isCartItem = Schema.is(cartItemSchema);

// A null stock explicitly means unlimited. Only missing live data uses the catalog.
export function resolveStock(live: number | null | undefined, catalog: number | null) {
  return live === undefined ? catalog : live;
}

export function availableItem(item: CartItem, stock: number | null): CartItem | null {
  if (stock !== null && stock <= 0) return null;
  const quantity = Math.min(item.quantity, item.type === "ticket" ? 1 : (stock ?? 999));
  if (item.stock === stock && item.quantity === quantity) return item;
  return { ...item, stock, quantity };
}

export function sanitizeCarts(raw: unknown): Carts {
  if (!Predicate.isObject(raw) || !Predicate.isObject(raw.carts)) return {};

  const sanitized: Carts = Object.create(null);
  for (const [editionId, items] of Object.entries(raw.carts)) {
    if (Array.isArray(items)) {
      const valid: CartItem[] = [];
      for (const item of items) {
        if (!isCartItem(item)) continue;
        const available = availableItem(item, item.stock);
        if (available) valid.push(available);
      }
      sanitized[editionId] = valid;
    }
  }
  return sanitized;
}

function initialCarts(): Carts {
  return sanitizeCarts(appLocalStorage.getJson<unknown>(CART_STORAGE_KEY, null));
}

const [carts, setCarts] = createSignal<Carts>(initialCarts(), {
  ownedWrite: true,
});

function update(editionId: string, items: CartItem[]) {
  setCarts((current) => {
    const next = { ...current, [editionId]: items };
    appLocalStorage.setJson(CART_STORAGE_KEY, { carts: next });
    return next;
  });
}

export const cart = {
  replace: update,
  items: (editionId: string) => carts()[editionId] ?? [],
  add(editionId: string, item: CartInput) {
    if (item.stock === 0 || !isCartItem({ ...item, quantity: 1 })) return;
    const items = cart.items(editionId);
    const existing = items.find(
      (candidate) => candidate.id === item.id && candidate.type === item.type,
    );
    if (
      item.type === "ticket" &&
      !existing &&
      items.some((i) => i.type === "ticket")
    )
      return;
    const max = item.type === "ticket" ? 1 : (item.stock ?? 999);
    update(
      editionId,
      existing
        ? items.map((candidate) =>
          candidate === existing
            ? {
              ...candidate,
              ...item,
              quantity: Math.min(candidate.quantity + 1, max),
            }
            : candidate,
        )
        : [...items, { ...item, quantity: 1 }],
    );
  },
  quantity(editionId: string, item: CartItem, quantity: number) {
    if (!Number.isSafeInteger(quantity)) return;
    if (quantity <= 0) return cart.remove(editionId, item.id, item.type);
    const max = item.type === "ticket" ? 1 : (item.stock ?? 999);
    update(
      editionId,
      cart
        .items(editionId)
        .map((candidate) =>
          candidate.id === item.id && candidate.type === item.type
            ? { ...candidate, quantity: Math.min(quantity, max) }
            : candidate,
        ),
    );
  },
  remove(editionId: string, id: string, type: CartItem["type"]) {
    update(
      editionId,
      cart
        .items(editionId)
        .filter((item) => item.id !== id || item.type !== type),
    );
  },
  clear: (editionId: string) => update(editionId, []),
  applyStock(editionId: string, updates: ReadonlyMap<string, StoreStockItem>) {
    const items = cart.items(editionId);
    if (!items.length) return false;
    let reduced = false;
    const next: CartItem[] = [];
    let changed = false;
    for (const item of items) {
      const position = updates.get(item.id);
      const available = position?.item_type === item.type
        ? availableItem(item, position.stock)
        : item;
      if (available !== item) changed = true;
      if (available?.quantity !== item.quantity) reduced = true;
      if (available) next.push(available);
    }
    if (changed) update(editionId, next);
    return reduced;
  },
};

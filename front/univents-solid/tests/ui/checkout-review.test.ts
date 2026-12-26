import { createRoot, flush } from "solid-js";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import {
  cart,
  resolveStock,
  type CartItem,
} from "@/features/products/model/cart";
import { reviewCart } from "@/features/purchases/api/review-cart";
import { useCheckoutReview } from "@/features/purchases/hooks/use-checkout-review";

const api = vi.hoisted(() => ({
  tickets: vi.fn(),
  products: vi.fn(),
  variants: vi.fn(),
  stock: vi.fn(),
  stream: vi.fn(),
}));
vi.mock("@/features/products/api", () => ({
  storeStockQueryOptions: () => ({ queryFn: api.stock }),
  productsQueryOptions: () => ({ queryFn: api.products }),
  productVariantsQueryOptions: (id: string) => ({
    queryFn: () => api.variants(id),
  }),
}));
vi.mock("@/features/tickets/api", () => ({
  ticketsQueryOptions: () => ({ queryFn: api.tickets }),
}));
vi.mock("@/features/products/hooks/use-inventory-stream", () => ({
  useInventoryStream: api.stream,
}));

const ticket: CartItem = {
  id: "t",
  type: "ticket",
  name: "Entrada",
  quantity: 1,
  price_cents: 0,
  stock: 1,
};
const product: CartItem = {
  id: "v",
  type: "product",
  productId: "p",
  name: "A - Azul",
  quantity: 3,
  price_cents: 100,
  stock: 5,
};
const position = { id: "t", item_type: "ticket", stock: 1 };
let dispose: (() => void) | undefined;
beforeEach(() => {
  vi.resetAllMocks();
  api.tickets.mockResolvedValue([ticket]);
  api.stock.mockResolvedValue([position]);
  api.products.mockResolvedValue([
    { id: "p", vendor_code: "A" },
    { id: "other", vendor_code: "B" },
  ]);
  api.variants.mockImplementation(async (id) =>
    id === "p" ? [{ id: "v", name: "Azul", price: 100 }] : [],
  );
});
afterEach(() => {
  dispose?.();
  dispose = undefined;
  cart.clear("edition");
  flush();
});

async function start() {
  cart.replace("edition", [ticket]);
  flush();
  const review = createRoot((stop) => {
    dispose = stop;
    return useCheckoutReview("edition", () => false);
  });
  flush();
  await vi.waitFor(() => expect(review.state()).toBe("ready"));
  return review;
}

it("blocks a free order if the ticket becomes paid and requires a fresh review", async () => {
  const review = await start();
  api.tickets.mockResolvedValue([{ ...ticket, price_cents: 500 }]);
  expect(await review.check()).toBeUndefined();
  flush();
  expect(review.state()).toBe("changed");
  expect(cart.items("edition")[0]?.price_cents).toBe(500);
  expect(await review.check()).toMatchObject([{ price_cents: 500 }]);
  expect(api.products).not.toHaveBeenCalled();
});

it("caps quantities and removes missing tickets", async () => {
  api.stock.mockResolvedValue([{ id: "v", item_type: "product", stock: 2 }]);
  const result = await reviewCart("edition", [product, ticket]);
  expect(result.changed).toBe(true);
  expect(result.items).toMatchObject([
    { id: "v", productId: "p", quantity: 2 },
  ]);
  api.variants.mockClear();
  api.stock.mockResolvedValue([{ id: "v", item_type: "product", stock: null }]);
  const fresh = await reviewCart("edition", result.items);
  expect(fresh.items[0]?.stock).toBeNull();
  expect(fresh.changed).toBe(false);
  expect(api.variants).toHaveBeenCalledExactlyOnceWith("p");
});

it("blocks checkout when prices cannot be verified and keeps the cart", async () => {
  const review = await start();
  api.tickets.mockRejectedValueOnce(new Error("offline"));
  expect(await review.check()).toBeUndefined();
  flush();
  expect(review.state()).toBe("failed");
  expect(cart.items("edition")).toEqual([ticket]);
  expect(await review.check()).toEqual([ticket]);
});

it("does not restore sold-out items from a slower request or start two checks", async () => {
  const review = await start();
  const pending = Promise.withResolvers<(typeof position)[]>();
  api.stock.mockReturnValueOnce(pending.promise);
  const first = review.check();
  expect(await review.check()).toBeUndefined();
  cart.clear("edition");
  api.stream.mock.calls[0]![2].onCartReduced();
  pending.resolve([position]);
  expect(await first).toBeUndefined();
  flush();
  expect(cart.items("edition")).toEqual([]);
  expect(review.state()).toBe("changed");
});

it("does not submit after leaving the checkout", async () => {
  const review = await start();
  const checking = review.check();
  dispose?.();
  dispose = undefined;
  expect(await checking).toBeUndefined();
});

it("keeps unlimited live stock even when the catalog still has a limit", () => {
  expect(resolveStock(null, 2)).toBeNull();
  expect(resolveStock(0, 2)).toBe(0);
  expect(resolveStock(undefined, 2)).toBe(2);
});

it("accepts a live increase without reconfirming or restoring the old stock", async () => {
  const review = await start();
  const pending = Promise.withResolvers<(typeof position)[]>();
  api.stock.mockReturnValueOnce(pending.promise);
  const check = review.check();
  cart.applyStock(
    "edition",
    new Map([["t", { id: "t", item_type: "ticket", stock: 9 }]]),
  );
  flush();
  pending.resolve([position]);
  expect(await check).toMatchObject([{ id: "t", stock: 9, quantity: 1 }]);
  flush();
  expect(review.state()).toBe("ready");
  expect(cart.items("edition")[0].stock).toBe(9);
});

it("stops requests on disposal even if the transport never responds", async () => {
  const review = await start();
  const started = Promise.withResolvers<AbortSignal>();
  api.stock.mockImplementationOnce(({ signal }) => {
    started.resolve(signal);
    return new Promise(() => {});
  });
  const check = review.check();
  const signal = await started.promise;
  dispose?.();
  dispose = undefined;
  expect(await check).toBeUndefined();
  expect(signal.aborted).toBe(true);
});

it("loads known variants once before the catalog resolves and checks current prices", async () => {
  const catalog = Promise.withResolvers<{ id: string; vendor_code: string }[]>();
  api.products.mockReturnValueOnce(catalog.promise);
  api.stock.mockResolvedValue(
    ["v", "w"].map((id) => ({ id, item_type: "product", stock: 5 })),
  );
  api.variants.mockResolvedValue([
    { id: "v", name: "Azul", price: 200 },
    { id: "w", name: "Verde", price: 300 },
  ]);
  const review = reviewCart("edition", [
    product,
    { ...product, id: "w" },
  ]);
  await vi.waitFor(() => expect(api.variants).toHaveBeenCalledWith("p"));
  catalog.resolve([{ id: "p", vendor_code: "A" }]);
  expect(await review).toMatchObject({
    changed: true,
    items: [{ price_cents: 200 }, { price_cents: 300 }],
  });
  expect(api.variants).toHaveBeenCalledTimes(1);
});

it("ignores removed products but blocks failed lookups for current products", async () => {
  api.stock.mockResolvedValue([{ id: "v", item_type: "product", stock: 5 }]);
  const lines = [product];
  api.products.mockResolvedValueOnce([]);
  api.variants.mockRejectedValue(new Error("offline"));
  expect(await reviewCart("edition", lines)).toEqual({ items: [], changed: true });
  await expect(reviewCart("edition", lines)).rejects.toBeDefined();
});

it("does not search other products when a variant is missing", async () => {
  api.stock.mockResolvedValue([{ id: "v", item_type: "product", stock: 5 }]);
  const result = await reviewCart("edition", [{ ...product, productId: "other" }]);
  expect(result).toEqual({ items: [], changed: true });
  expect(api.variants).toHaveBeenCalledExactlyOnceWith("other");
});

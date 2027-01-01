import { expect, it, vi } from "vitest";
import type { QueryClient } from "@tanstack/query-core";
import { loadProductsWithVariants, storePageQueryOptions } from "@/features/products/api";
import { productKeys } from "@/features/products/api/query-keys";

it("starts loading variants while store stock is still pending", async () => {
  const stock = Promise.withResolvers<never[]>();
  const product = { id: "p" };
  const variant = { id: "v" };
  const query = vi.fn()
    .mockResolvedValueOnce({ id: "event" })
    .mockResolvedValueOnce([{ id: "edition" }])
    .mockResolvedValueOnce([])
    .mockResolvedValueOnce([product])
    .mockReturnValueOnce(stock.promise)
    .mockResolvedValueOnce([variant]);
  const client = { query } as unknown as QueryClient;
  const page = storePageQueryOptions("slug", false, client, "edition").queryFn();
  await vi.waitFor(() => expect(query).toHaveBeenCalledWith(
    expect.objectContaining({ queryKey: productKeys.variants(product.id) }),
  ));
  stock.resolve([]);
  expect((await page)?.products).toEqual([{ product, variants: [variant] }]);
});

it("limits variant requests to four, refills free slots and preserves product order", async () => {
  const products = Array.from({ length: 6 }, (_, i) => ({ id: String(i) }));
  const requests = products.map(() => Promise.withResolvers<never[]>());
  const query = vi.fn()
    .mockResolvedValueOnce(products)
    .mockImplementation(({ queryKey }) => requests[Number(queryKey.at(-1))].promise);
  const result = loadProductsWithVariants({ query } as unknown as QueryClient, "ed");
  await vi.waitFor(() => expect(query).toHaveBeenCalledTimes(5));
  requests[2]!.resolve([]);
  await vi.waitFor(() => expect(query).toHaveBeenCalledTimes(6));
  for (const request of requests) request.resolve([]);
  expect(await result).toEqual(products.map((product) => ({ product, variants: [] })));
});

it("preserves the original error when a variant request fails", async () => {
  const error = new Error("offline");
  const query = vi.fn().mockResolvedValueOnce([{ id: "p" }]).mockRejectedValueOnce(error);
  await expect(loadProductsWithVariants({ query } as unknown as QueryClient, "ed"))
    .rejects.toBe(error);
});

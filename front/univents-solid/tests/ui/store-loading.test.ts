import { expect, it, vi } from "vitest";
import type { QueryClient } from "@tanstack/query-core";
import { storePageQueryOptions } from "@/features/products/api";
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

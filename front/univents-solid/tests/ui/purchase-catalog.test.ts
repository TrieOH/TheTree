import { QueryClient } from "@tanstack/query-core";
import { expect, it, vi } from "vitest";
import { productKeys } from "@/features/products/api/query-keys";
import { resolvePurchaseCatalog } from "@/features/purchases/api/purchase-catalog";

const first = "00000000-0000-4000-8000-000000000001";
const second = "00000000-0000-4000-8000-000000000002";
const variant = { id: first, name: "Azul", gallery_urls: ["image"] };
const purchase = (...ids: string[]) => ({
  edition_id: "ed",
  items: ids.map((item_id) => ({ item_type: "product", item_id })),
});

function setup() {
  const client = new QueryClient();
  const products = Array.from({ length: 20 }, (_, i) => ({ id: String(i) }));
  const query = vi.spyOn(client, "query").mockImplementation(async ({ queryKey }) => {
    if (queryKey[2] === "listEditionProducts") return products;
    if (queryKey.at(-1) === "0") throw new Error("offline");
    if (queryKey.at(-1) === "1") return [variant];
    if (queryKey.at(-1) === "19") return [{ ...variant, id: second }];
    return [];
  });
  return { client, query };
}

it("shares one bounded search across purchase lines and keeps partial results", async () => {
  const { client, query } = setup();
  const result = await resolvePurchaseCatalog(client, purchase(first, first));
  expect(result[`product:${first}`]).toMatchObject({ name: "Azul", image: "image" });
  expect(query).toHaveBeenCalledTimes(5);
});

it("checks cached matches first and uses the refreshed data", async () => {
  const { client, query } = setup();
  client.setQueryData(productKeys.variants("19"), [{ id: second, name: "Old" }]);
  const result = await resolvePurchaseCatalog(client, purchase(second));
  expect(result[`product:${second}`]?.name).toBe("Azul");
  expect(query).toHaveBeenCalledTimes(2);
  client.clear();
});

it("continues until every distinct variant has been resolved", async () => {
  const { client, query } = setup();
  const result = await resolvePurchaseCatalog(client, purchase(first, second));
  expect(Object.keys(result)).toHaveLength(2);
  expect(query).toHaveBeenCalledTimes(21);
});

it("does not load products without a valid variant id", async () => {
  const { client, query } = setup();
  expect(await resolvePurchaseCatalog(client, purchase("invalid"))).toEqual({});
  expect(query).not.toHaveBeenCalled();
});

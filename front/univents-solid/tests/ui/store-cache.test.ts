import { QueryClient } from "@tanstack/query-core";
import { expect, it } from "vitest";
import { eventKeys } from "@/features/events/api/query-keys";
import { invalidateStore } from "@/features/products/api/cache";
import { productKeys } from "@/features/products/api/query-keys";
import { ticketKeys } from "@/features/tickets/api/query-keys";

it.each(["variant", "product", "ticket"] as const)(
  "refreshes the affected edition after a %s change",
  (kind) => {
    const client = new QueryClient();
    const page = [...productKeys.storePage("slug", false), null];
    const other = [...productKeys.storePage("slug", true), "other"];
    const affected = [
      eventKeys.catalog("ed", false),
      eventKeys.catalog("ed", true),
      productKeys.stock("ed"),
      ...(kind === "ticket"
        ? [ticketKeys.byEdition("ed")]
        : [productKeys.variants("p")]),
      ...(kind === "product" ? [productKeys.byEdition("ed")] : []),
    ];
    const unaffected = [
      eventKeys.catalog("other", false),
      productKeys.stock("other"),
      productKeys.variants("other"),
    ];
    for (const key of [...affected, ...unaffected])
      client.setQueryData(key, []);
    client.setQueryData(page, { edition: { id: "ed" } });
    client.setQueryData(other, { edition: { id: "other" } });
    invalidateStore(client, { kind, editionId: "ed", productId: "p" });
    for (const key of [...affected, page])
      expect(client.getQueryState(key)?.isInvalidated).toBe(true);
    for (const key of [...unaffected, other])
      expect(client.getQueryState(key)?.isInvalidated).toBe(false);
    client.clear();
  },
);

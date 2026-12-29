import { expect, test } from "bun:test";
import { refundSearch } from "../src/features/refunds/model/refunds";
import { sellerSearch } from "../src/features/sellers/model/seller";
import { webhookSearch } from "../src/features/webhooks/model/webhooks";

test("um filtro que a página não tem é o mesmo que nenhum", () => {
  expect(webhookSearch.parse({ view: "events", status: "failed" })).toEqual({
    view: "events",
    status: "failed",
  });
  expect(webhookSearch.parse({ view: "x", status: 3, event: "a" })).toEqual({
    view: undefined,
    status: undefined,
    event: "a",
  });
  expect(sellerSearch.parse({ state: "toString" }).state).toBeUndefined();
  expect(refundSearch.parse({}).status).toBeUndefined();
});

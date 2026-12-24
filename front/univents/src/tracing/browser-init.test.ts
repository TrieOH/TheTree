// @vitest-environment jsdom
import {
  getTraceparent,
  initBrowserTracing,
  withSpan,
} from "@trieoh/front-core/tracing/browser";
import { describe, expect, it } from "vitest";

// initBrowserTracing registers the provider, context manager and W3C
// propagator by hand (sdk-trace 3.x dropped WebTracerProvider.register()).
// If any of the three is missing, no traceparent comes out.
describe("initBrowserTracing", () => {
  it("propagates the active span as a W3C traceparent", async () => {
    initBrowserTracing("univents-web");

    const inside = await withSpan("test.operation", () => getTraceparent());

    expect(inside).toMatch(/^00-[0-9a-f]{32}-[0-9a-f]{16}-01$/);
  });
});

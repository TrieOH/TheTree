import { env } from "cloudflare:workers";
import { TRACES_INGEST_PATH } from "@trieoh/front-core/tracing/constants";
import { afterEach, expect, it, vi } from "vitest";
import worker from "../../src/server";

afterEach(() => vi.unstubAllGlobals());

it("sends browser spans to the OTLP collector with Worker credentials", async () => {
  const upstream = vi.fn(async (_url: string, _init: RequestInit) => new Response());
  vi.stubGlobal("fetch", upstream);
  const payload = JSON.stringify({ resourceSpans: [] });

  const response = await worker.fetch(
    new Request(`https://identityx.example${TRACES_INGEST_PATH}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: payload,
    }),
    env,
  );

  expect(response.status).toBe(204);
  expect(upstream).toHaveBeenCalledOnce();
  const [url, init] = upstream.mock.calls[0];
  expect(url).toBe("https://collector.example.org/v1/traces");
  expect(new Headers(init.headers).get("Authorization")).toBe("Bearer test");
  expect(new TextDecoder().decode(init.body as ArrayBuffer)).toBe(payload);
});

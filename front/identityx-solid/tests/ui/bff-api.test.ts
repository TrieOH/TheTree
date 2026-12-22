import { configureApiClient, createOrvalTransport } from "@trieoh/api-client";
import { createBffProxyFetchers, httpBffTransport } from "@trieoh/front-core/auth/bff/client";
import { listProjects } from "@trieoh/identityx-api";
import { afterEach, expect, it, vi } from "vitest";

afterEach(() => {
  configureApiClient({ baseURL: "" });
  vi.unstubAllGlobals();
});

it("routes a generated dashboard request through the same-origin BFF", async () => {
  const fetch = vi.fn(async (_url: string, _init: RequestInit) =>
    Response.json({ success: true, code: 200, data: { items: [] } }),
  );
  vi.stubGlobal("fetch", fetch);
  const { authFetcher } = createBffProxyFetchers(httpBffTransport);
  configureApiClient({ baseURL: "", transport: createOrvalTransport(authFetcher) });

  await expect(listProjects()).resolves.toMatchObject({ status: 200, data: { items: [] } });
  const [url, init] = fetch.mock.calls[0];
  expect(url).toBe("/auth/bff");
  expect(init.credentials).toBe("same-origin");
  const payload = JSON.parse(String(init.body));
  expect(payload).toMatchObject({ op: "request", input: { path: "/projects", method: "GET" } });
  expect(new Headers(payload.input.headers).has("Authorization")).toBe(false);
});

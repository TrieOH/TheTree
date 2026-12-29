import { cleanup, render } from "@solidjs/testing-library";
import { configureApiClient, createOrvalTransport } from "@trieoh/api-client";
import { createBffProxyFetchers } from "@trieoh/front-core/auth/bff/client";
import { TanStackQueryProvider } from "@trieoh/front-core-solid";
import type { CreateCheckoutRequest } from "@trieoh/univents-api/schemas";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { bffTransport } from "../../src/features/auths/api/bff-client";
import {
  useCreateCheckoutMutation,
  useRefundPurchaseMutation,
} from "../../src/features/purchases/api/mutations";
import { createAppQueryClient } from "../../src/shared/lib/query-client";

const EDITION = "0199a000-0000-7000-8000-000000000001";
const PURCHASE = "0199a000-0000-7000-8000-000000000002";

// The server got the request and charged, but the browser never learns it.
const lostReplies = {
  "the connection drops": () => Promise.reject(new TypeError("Failed to fetch")),
  "a proxy answers 502": () => Promise.resolve(failure(502)),
  "a proxy answers 504": () => Promise.resolve(failure(504)),
  "the API answers 429": () => Promise.resolve(failure(429)),
};

const failure = (code: number) =>
  Response.json({ success: false, code, message: "Request failed" }, { status: code });

const fetchMock = vi.fn<typeof fetch>();

/** The API paths the browser sent, in order. */
const sentPaths = () =>
  fetchMock.mock.calls.map(([, init]) => {
    const { input } = JSON.parse(String(init?.body)) as { input: { path: string; method: string } };
    return `${input.method} ${input.path}`;
  });

function mountMutation<T>(useMutation: () => T): T {
  let mutation!: T;
  function Consumer() {
    mutation = useMutation();
    return null;
  }
  const client = createAppQueryClient();
  render(() => <TanStackQueryProvider client={client}><Consumer /></TanStackQueryProvider>);
  return mutation;
}

beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  // The same wiring as App.tsx.
  const { authFetcher } = createBffProxyFetchers(bffTransport, { routeAccountRequests: true });
  configureApiClient({ baseURL: "", transport: createOrvalTransport(authFetcher) });
});

afterEach(() => {
  cleanup();
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

describe.each(Object.entries(lostReplies))("when %s", (_, reply) => {
  it("sends the checkout only once", async () => {
    fetchMock.mockImplementation(reply);
    const checkout = mountMutation(useCreateCheckoutMutation);

    await expect(
      checkout.mutateAsync({ editionId: EDITION, data: { items: [] } as unknown as CreateCheckoutRequest }),
    ).rejects.toThrow();

    expect(sentPaths()).toEqual([`POST /editions/${EDITION}/checkout`]);
  });

  it("sends the refund only once", async () => {
    fetchMock.mockImplementation(reply);
    const refund = mountMutation(useRefundPurchaseMutation);

    await expect(refund.mutateAsync({ purchaseId: PURCHASE })).rejects.toThrow();

    expect(sentPaths()).toEqual([`POST /purchases/${PURCHASE}/refund`]);
  });
});

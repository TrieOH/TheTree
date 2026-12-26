import { expect, test } from "bun:test";
import { AuthInterceptor } from "../src/core/interceptor";
import { createTokenStore } from "../src/store/token-store";
import { createMemoryStorage } from "../src/utils/storage-adapter";

function setup() {
  const store = createTokenStore({
    access: createMemoryStorage(),
    persistent: createMemoryStorage(),
  });
  const expiry = Date.now() + 3600000;
  store.setAccessToken("old");
  store.setRefreshToken("refresh");
  store.setAccessExpiry(expiry);
  store.setRefreshExpiry(expiry);
  const pending = Promise.withResolvers<Response>();
  const started = Promise.withResolvers<void>();
  const calls: string[] = [];
  const client = new AuthInterceptor({
    baseURL: "https://example.test",
    tokenStore: store,
    fetch: (async (url, init) => {
      if (String(url).endsWith("/auth/refresh")) {
        calls.push("refresh");
        return Response.json({
          access_token: "new.e30.token",
          refresh_token: "rotated",
          access_expires_at: new Date(expiry),
          refresh_expires_at: new Date(expiry),
        });
      }
      const auth = new Headers(init?.headers).get("Authorization")!;
      calls.push(auth);
      if (auth === "Bearer old" && String(url).endsWith("/slow")) {
        started.resolve();
        return pending.promise;
      }
      return new Response(null, { status: auth === "Bearer old" ? 401 : 200 });
    }) as typeof fetch,
  });
  return { client, store, calls, started, pending };
}

test("a late 401 reuses the refresh completed by another request", async () => {
  const { client, calls, started, pending } = setup();
  const slow = client.fetch("/slow");
  await started.promise;
  expect((await client.fetch("/fast")).status).toBe(200);
  pending.resolve(new Response(null, { status: 401 }));
  expect((await slow).status).toBe(200);
  expect(calls).toEqual([
    "Bearer old", "Bearer old", "refresh", "Bearer new.e30.token", "Bearer new.e30.token",
  ]);
});

test("a late 401 does not replay a write under a new login", async () => {
  const { client, store, calls, started, pending } = setup();
  const slow = client.fetch("/slow", { method: "POST" });
  await started.promise;
  store.setAccessToken("other");
  store.setRefreshToken("other-refresh");
  pending.resolve(new Response(null, { status: 401 }));
  expect((await slow).status).toBe(401);
  expect(calls).toEqual(["Bearer old"]);
});

test("concurrent refresh calls share one request", async () => {
  const { client, calls } = setup();
  await Promise.all([client.refreshToken(), client.refreshToken()]);
  expect(calls).toEqual(["refresh"]);
});

test("a refresh finishing after logout cannot restore the session", async () => {
  const { client, store } = setup();
  const refresh = client.refreshToken();
  store.clear();
  await expect(refresh).rejects.toThrow("Session changed");
  expect(store.getAccessToken()).toBeNull();
  expect(store.getRefreshToken()).toBeNull();
});

test("a refresh of a different login cannot authorize an earlier request", async () => {
  const { client, store, calls, started, pending } = setup();
  const slow = client.fetch("/slow", { method: "POST" });
  await started.promise;
  store.setAccessToken("other");
  store.setRefreshToken("other-refresh");
  await client.refreshToken();
  pending.resolve(new Response(null, { status: 401 }));
  expect((await slow).status).toBe(401);
  expect(calls).toEqual(["Bearer old", "refresh"]);
});

test("a changed refresh session alone prevents a late retry", async () => {
  const { client, store, calls, started, pending } = setup();
  const slow = client.fetch("/slow");
  await started.promise;
  store.setRefreshToken("other-refresh");
  pending.resolve(new Response(null, { status: 401 }));
  expect((await slow).status).toBe(401);
  expect(calls).toEqual(["Bearer old"]);
});

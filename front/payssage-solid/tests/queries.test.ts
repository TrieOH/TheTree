import { afterEach, expect, mock, test } from "bun:test";
import {
  getIntentQuery,
  listMyInvitationsQuery,
  listOrganizationMembersQuery,
  listOrganizationsQuery,
  listWalletKeysQuery,
  listWalletSellersQuery,
  revokeWalletKeyMutation,
} from "@gen/queries";
import { configureApiClient } from "@trieoh/api-client";
import type { Wallet } from "@trieoh/payssage-api/schemas";

// The rest of the package is components, which only Vite can load.
mock.module(
  "@trieoh/front-core-solid",
  () => import("../../../lib/ts/front-core-solid/src/providers/tanstack-query"),
);
const { appQueryClient: client } =
  await import("../src/shared/lib/query-client");
const { keepCacheOf } = await import("../src/shared/lib/cache-owner");
const { organizationsQuery } =
  await import("../src/features/admin/api/workspace");
const { sellersQuery } = await import("../src/features/sellers/api");
const { pageQuery, reportQuery, transactionsQuery } =
  await import("../src/features/transactions/api");
const { everyWallet, readScope } =
  await import("../src/features/transactions/model/search");
const { featureOf, send } = await import("../src/shared/lib/queries");

afterEach(() => client.clear());

const wallet = { id: "w", sandbox: false } as Wallet;
const old = (queryKey: readonly unknown[]) =>
  client.getQueryState(queryKey)?.isInvalidated;

test("quem entra depois não vê o que era de outra pessoa", () => {
  const { queryKey } = organizationsQuery;
  keepCacheOf("ana");
  client.setQueryData(queryKey, ["da Ana"]);
  keepCacheOf("ana");
  expect(client.getQueryData<string[]>(queryKey)).toEqual(["da Ana"]);
  keepCacheOf("bia");
  expect(client.getQueryData(queryKey)).toBeUndefined();
});
test("o cache separa carteira, ambiente, filtros, cursor e todas as carteiras", () => {
  const every = everyWallet([wallet], "o", undefined);
  const keys = [
    pageQuery(wallet, { sandbox: false }),
    pageQuery({ ...wallet, id: "other" }, { sandbox: false }),
    pageQuery(wallet, { sandbox: true }),
    pageQuery(wallet, { sandbox: false, cursor: "next" }),
    pageQuery(wallet, { sandbox: false, method: "pix" }),
    pageQuery(every, { sandbox: false }),
    pageQuery(everyWallet([wallet], undefined, undefined), { sandbox: false }),
  ].map(({ queryKey }) => JSON.stringify(queryKey));
  expect(new Set(keys).size).toBe(keys.length);
});
test("o relatório e a lista não ocupam o mesmo lugar no cache", () => {
  const scope = readScope({});
  expect(reportQuery(wallet, scope).queryKey).not.toEqual(
    transactionsQuery(wallet, scope).queryKey,
  );
});
test("os vendedores de cada ambiente ficam separados e envelhecem juntos", async () => {
  const real = sellersQuery(wallet).queryKey;
  const tests = sellersQuery({ ...wallet, sandbox: true }).queryKey;
  client.setQueryData(real, []);
  client.setQueryData(tests, []);
  expect(real).not.toEqual(tests);
  await client.invalidateQueries({ queryKey: listWalletSellersQuery.queryKey });
  expect([old(real), old(tests)]).toEqual([true, true]);
});
test("dinheiro que se move envelhece as listas, o relatório e o pagamento", async () => {
  const scope = readScope({});
  const about = [
    transactionsQuery(wallet, scope).queryKey,
    reportQuery(wallet, scope).queryKey,
    getIntentQuery("p").queryKey,
  ];
  for (const key of about) client.setQueryData(key, {});
  client.setQueryData(listWalletKeysQuery("w").queryKey, []);
  await client.invalidateQueries(featureOf(getIntentQuery));
  expect(about.map(old)).toEqual([true, true, true]);
  expect(old(listWalletKeysQuery("w").queryKey)).toBe(false);
});
test("pedir as organizações de novo não pede a equipe, os convites nem as excluídas", async () => {
  const others = [
    listOrganizationMembersQuery("o").queryKey,
    listMyInvitationsQuery().queryKey,
    listOrganizationsQuery({ deleted: true }).queryKey,
  ];
  for (const key of [organizationsQuery.queryKey, ...others])
    client.setQueryData(key, []);
  await client.invalidateQueries({
    queryKey: organizationsQuery.queryKey,
    exact: true,
  });
  expect(old(organizationsQuery.queryKey)).toBe(true);
  expect(others.map(old)).toEqual([false, false, false]);
});
test("uma escrita gerada chama a API sem recarregar a área inteira", async () => {
  const calls: string[] = [];
  configureApiClient({
    baseURL: "",
    transport: async (url, options) => {
      calls.push(`${options.method} ${url}`);
      return { data: undefined, status: 204, headers: new Headers() } as never;
    },
  });
  const { queryKey } = listWalletKeysQuery("w");
  client.setQueryData(queryKey, []);
  await send(revokeWalletKeyMutation, { walletId: "w", keyId: "k" });
  expect(calls).toEqual(["DELETE /wallets/w/keys/k"]);
  expect(old(queryKey)).toBe(false);
});

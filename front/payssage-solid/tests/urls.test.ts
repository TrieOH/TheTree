import { afterAll, expect, test } from "bun:test";
import {
  getGroupQuery,
  getOrderQuery,
  getOrganizationMemberByEmailQuery,
} from "@gen/queries";
import { configureApiClient } from "@trieoh/api-client";

const asked: string[] = [];
configureApiClient({
  baseURL: "",
  transport: async <T>(url: string) => {
    asked.push(url);
    return { data: {} as T, status: 200, headers: new Headers() };
  },
});
afterAll(() => configureApiClient({ baseURL: "" }));

const urlOf = async (query: { queryFn: () => Promise<unknown> }) => {
  await query.queryFn();
  return asked.at(-1);
};

test("um ID com caractere especial chega inteiro, convertido uma vez só", async () => {
  expect(await urlOf(getGroupQuery("w", "vip/2026?a", { sandbox: true }))).toBe(
    "/wallets/w/groups/vip%2F2026%3Fa?sandbox=true",
  );
  expect(await urlOf(getOrderQuery("w", "100%/x"))).toContain("/100%25%2Fx");
  expect(
    await urlOf(getOrganizationMemberByEmailQuery("o", "ana+1@x.com")),
  ).toContain("/ana%2B1%40x.com");
});

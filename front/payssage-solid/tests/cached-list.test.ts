import { expect, test } from "bun:test";
import { createQueryClient } from "../../../lib/ts/front-core-solid/src/providers/tanstack-query";
import {
  change,
  listWalletKeysQuery,
  revokeWalletKeyMutation,
} from "@gen/queries";
import { configureApiClient } from "@trieoh/api-client";
import type { NotificationList, WalletKey } from "@trieoh/payssage-api/schemas";
import { markRead } from "../src/features/notifications/model/notification";
import { teamRows } from "../src/features/organizations/model/organization";
import { byWallet } from "../src/features/transactions/model/report";
import { everyWallet } from "../src/features/transactions/model/search";
import {
  oldestFirst,
  patch,
  put,
  without,
} from "../src/shared/lib/cached-list";

interface Thing {
  id: string;
  name: string;
}
const one = { id: "1", name: "Um" };
const two = { id: "2", name: "Dois" };

test("o que a API respondeu entra na lista sem mudar o resto", () => {
  expect(put<Thing>(two)([one])).toEqual([one, two]);
  expect(put<Thing>({ ...one, name: "Novo" })([one, two])).toEqual([
    { id: "1", name: "Novo" },
    two,
  ]);
  expect(patch<Thing>("2", { name: "Outro" })([one, two])[1].name).toBe(
    "Outro",
  );
  expect(without<Thing>("1")([one, two])).toEqual([two]);
});
const keys = listWalletKeysQuery("w");
const key = (id: string, revoked_at: string | null = null) =>
  ({ id, name: id, revoked_at }) as WalletKey;
/** Revokes a key as the page does, and says what is asked of the API. */
async function revoke(client: ReturnType<typeof createQueryClient>) {
  const calls: string[] = [];
  configureApiClient({
    baseURL: "",
    transport: async (url, options) => {
      calls.push(`${options.method} ${url}`);
      return { data: undefined, status: 204, headers: new Headers() } as never;
    },
  });
  await revokeWalletKeyMutation(client, {
    update: ({ keyId }) => [
      change(keys, patch(keyId, { revoked_at: "agora" })),
    ],
  }).mutationFn({ walletId: "w", keyId: "1" });
  return calls;
}
test("uma lista que ninguém abriu continua para ser pedida", async () => {
  const client = createQueryClient();
  await revoke(client);
  expect(client.getQueryData(keys.queryKey)).toBeUndefined();
});
test("revogar marca a chave na lista, sem tirar nem pedir de novo", async () => {
  const client = createQueryClient();
  client.setQueryData(keys.queryKey, [key("1"), key("2")]);
  expect(await revoke(client)).toEqual(["DELETE /wallets/w/keys/1"]);
  expect(client.getQueryData<WalletKey[]>(keys.queryKey)).toEqual([
    key("1", "agora"),
    key("2"),
  ]);
  expect(client.getQueryState(keys.queryKey)?.isInvalidated).toBe(false);
});
test("a ordem não muda quando a API devolve em outra", () => {
  const item = (id: string, created_at: string) => ({ id, created_at });
  const first = item("a", "2026-01-01T00:00:00Z");
  const second = item("b", "2026-01-01T00:00:00.5Z");
  expect(oldestFirst([second, first])).toEqual([first, second]);
});
test("ler um aviso ou todos muda a contagem sem pedir a lista", () => {
  const page = {
    items: [
      { id: "1", read_at: null },
      { id: "2", read_at: "antes" },
    ],
    next_cursor: null,
    unread_count: 4,
  } as unknown as NotificationList;
  const read = markRead(page, "agora", "1");
  expect(read.unread_count).toBe(3);
  expect(read.items.map((item) => item.read_at)).toEqual(["agora", "antes"]);
  expect(markRead(page, "agora").unread_count).toBe(0);
});
test("as transações de todas as carteiras são do lado real, se houver", () => {
  const real = { sandbox: false };
  const test = { sandbox: true };
  expect(everyWallet([test, real], "o", undefined).sandbox).toBe(false);
  expect(everyWallet([test, test], "o", undefined).sandbox).toBe(true);
  expect(everyWallet([test, real], "o", true).sandbox).toBe(true);
});
test("cada carteira soma só o que é dela, e a que mais vendeu vem primeiro", () => {
  const sale = (wallet_id: string, amount_cents: number) =>
    ({
      wallet_id,
      amount_cents,
      status: "succeeded",
      refunded_cents: 0,
      fee_cents: 0,
      fee_received_cents: null,
      fee_refunded_cents: 0,
    }) as Parameters<typeof byWallet>[0][number];
  const rows = byWallet([sale("a", 100), sale("b", 900), sale("a", 200)]);
  expect(rows.map(({ id, approved }) => [id, approved])).toEqual([
    ["b", 900],
    ["a", 300],
  ]);
});
test("a equipe junta quem entrou e quem foi convidado", () => {
  const member = {
    organization_id: "o",
    member_id: "m",
    role: "admin" as const,
    joined_at: "2026-01-01T00:00:00Z",
  };
  const invitation = {
    id: "i",
    organization_id: "o",
    organization_name: "Org",
    email: "ana@exemplo.com",
    role: "member" as const,
    invited_by: "m",
    status: "pending" as const,
    expires_at: "2026-01-09T00:00:00Z",
    created_at: "2026-01-02T00:00:00Z",
  };
  expect(
    teamRows(
      [member],
      [invitation],
      [{ id: "m", email: "eu@exemplo.com" }],
    ).map(({ id, email, role }) => [id, email, role]),
  ).toEqual([
    ["m", "eu@exemplo.com", "admin"],
    ["i", "ana@exemplo.com", "member"],
  ]);
});

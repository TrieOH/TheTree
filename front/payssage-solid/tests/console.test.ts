import { expect, test } from "bun:test";
import { roleReaches } from "../src/features/admin/model/workspace";
import {
  actionsOf,
  actorName,
  auditFilters,
  changesIn,
} from "../src/features/audit/model/audit";
import { notificationLink } from "../src/features/notifications/model/notification";
import {
  sellerRows,
  sellerStateOf,
} from "../src/features/sellers/model/seller";
import {
  readSettings,
  settingsForm,
} from "../src/features/wallets/model/settings";
import { endpointInput } from "../src/features/webhooks/model/webhooks";

const wallet = {
  id: "wallet",
  owner_id: "actor",
  organization_id: null,
  name: "Loja online",
  sandbox: false,
  fee_bps: 250,
  default_deadline_minutes: 30,
  refunds_allowed: true,
  donations_allowed: false,
  notify: "owner",
  card_attempt_limit: 5,
  created_at: "2026-09-01T10:00:00Z",
  deleted_at: null,
} as const;

test("cada papel faz também o que os anteriores fazem", () => {
  expect(roleReaches("owner", "admin")).toBe(true);
  expect(roleReaches("finance", "finance")).toBe(true);
  expect(roleReaches("finance", "admin")).toBe(false);
  expect(roleReaches("member", "finance")).toBe(false);
  expect(roleReaches(undefined, "member")).toBe(false);
});

test("a taxa digitada vira pontos-base", () => {
  const read = (fee: string) =>
    readSettings({ ...wallet, fee_bps: 0 }, { ...settingsForm(wallet), fee });
  expect(read("2,5").changes?.fee_bps).toBe(250);
  expect(read("7.25").changes?.fee_bps).toBe(725);
  expect(read("100").changes?.fee_bps).toBe(10000);
  for (const text of ["", "101", "-1", "2,555", "abc"])
    expect(Object.keys(read(text).errors)).toEqual(["fee"]);
});
test("as configurações mandam só o que mudou", () => {
  const form = settingsForm(wallet);
  expect(readSettings(wallet, form)).toMatchObject({
    changes: undefined,
    changed: false,
  });
  expect(
    readSettings(wallet, { ...form, fee: "3", deadline: "0", refunds: false }),
  ).toMatchObject({
    changes: {
      fee_bps: 300,
      default_deadline_minutes: 0,
      refunds_allowed: false,
    },
  });
  const wrong = readSettings(wallet, { ...form, name: " ", attempts: "16" });
  expect(wrong.changes).toBeUndefined();
  expect(wrong.changed).toBe(true);
  expect(Object.keys(wrong.errors)).toEqual(["name", "attempts"]);
});

const seller = {
  id: "seller",
  wallet_id: "wallet",
  provider: "mercadopago",
  provider_user_id: "123",
  sandbox: false,
  connected: true,
  ready: true,
  paused: false,
  methods: ["pix"],
  created_at: "2026-09-01T10:00:00Z",
  revoked_at: null,
} as unknown as Parameters<typeof sellerRows>[0][number];

test("a situação do vendedor diz se ele pode receber", () => {
  expect(sellerStateOf(seller)).toBe("connected");
  expect(sellerStateOf({ ...seller, paused: true })).toBe("paused");
  expect(sellerStateOf({ ...seller, connected: false, ready: false })).toBe(
    "pending",
  );
  expect(
    sellerStateOf({ ...seller, connected: false, revoked_at: "2026-10-01" }),
  ).toBe("lost");
});
test("quem vendeu mais vem primeiro e quem não vendeu continua na lista", () => {
  const sales = (seller_id: string, currency: string, sales_cents: number) =>
    ({ seller_id, currency, sales_cents }) as unknown as NonNullable<
      Parameters<typeof sellerRows>[1]
    >[number];
  const rows = sellerRows(
    [seller, { ...seller, id: "quiet" }, { ...seller, id: "best" }],
    [
      sales("seller", "BRL", 100),
      sales("seller", "USD", 50),
      sales("best", "BRL", 900),
      sales("gone", "BRL", 1),
    ],
  );
  expect(rows.map((row) => row.id)).toEqual([
    "bestBRL",
    "sellerBRL",
    "sellerUSD",
    "quiet",
  ]);
});

test("a auditoria mostra só o que mudou", () => {
  expect(
    changesIn({
      before: { fee_bps: 250, name: "Loja" },
      after: { fee_bps: 300, name: "Loja" },
    }),
  ).toEqual([{ name: "Taxa", was: "2,5%", is: "3%" }]);
  expect(changesIn({ before: null, after: { can_refund: true } })).toEqual([
    { name: "Devolve pagamentos", was: undefined, is: "Sim" },
  ]);
});
test("a auditoria fala de permissões e de quem recebeu com palavras", () => {
  const id = "01a17001-4c1e-7a2b-9f3d-000000007919";
  expect(
    changesIn({ before: { role: "member" }, after: { role: "finance" } }),
  ).toEqual([{ name: "Permissão", was: "Membro", is: "Financeiro" }]);
  expect(changesIn({ before: null, after: { to: id } })).toEqual([
    { name: "Para", was: undefined, is: "01a17001…7919" },
  ]);
});
test("cada auditoria só oferece as ações que acontecem nela", () => {
  const offered = (kind: Parameters<typeof actionsOf>[0]) =>
    Object.keys(actionsOf(kind));
  expect(offered("wallet")).toContain("payment.refunded");
  expect(offered("wallet")).not.toContain("member.removed");
  expect(offered("wallet")).not.toContain("account.closed");
  expect(offered("organization")).toContain("member.removed");
  expect(auditFilters({ target: "p", period: "all" })).toEqual({
    action: undefined,
    target_id: "p",
  });
});
test("a auditoria diz quem fez com o que se sabe da pessoa ou da chave", () => {
  const id = "01a17001-4c1e-7a2b-9f3d-000000007919";
  const person = { actor_kind: "person", actor_id: id, key_name: "" } as const;
  expect(actorName(person, id)).toBe("Você");
  expect(actorName(person, "outra")).toStartWith("Pessoa 01a17001");
  expect(actorName({ ...person, actor_id: null })).toBe("Alguém da equipe");
  expect(actorName({ ...person, actor_kind: "key", key_name: "Totem" })).toBe(
    "Chave Totem",
  );
  expect(actorName({ ...person, actor_kind: "payssage" })).toBe("Payssage");
});
test("um aviso leva para a página da carteira em que aconteceu", () => {
  const details = { wallet_id: "w", organization_id: "o", name: "Loja" };
  expect(
    notificationLink({ kind: "dispute_opened", reference_id: "p", details }),
  ).toEqual({
    to: "/admin/transactions/$intentId",
    params: { intentId: "p" },
    search: { org: "o", wallet: "w" },
  });
  expect(
    notificationLink({ kind: "deleted", reference_id: "p", details }),
  ).toEqual({ to: "/admin/wallets", search: { org: "o" } });
  expect(
    notificationLink({
      kind: "deleted",
      reference_id: "o",
      details: { organization_id: "o", name: "Festival" },
    }),
  ).toEqual({ to: "/admin/organizations", search: { status: "deleted" } });
  expect(
    notificationLink({ kind: "transfer_accepted", reference_id: "p", details }),
  ).toBeUndefined();
});
test("o endpoint precisa de um endereço da web", () => {
  const valid = (url: string) =>
    endpointInput.safeParse({ name: "App", url }).success;
  expect(valid("https://exemplo.com/hook")).toBe(true);
  expect(valid("exemplo.com")).toBe(false);
  expect(valid("ftp://exemplo.com")).toBe(false);
});

import { expect, test } from "bun:test";
import {
  deletionBlock,
  deletionContents,
  erasedAt,
} from "../src/features/deletion/model/deletion";
import {
  ME,
  MEMBER,
  offerTo,
  receiverText,
  walletDestinations,
} from "../src/features/transfers/model/transfer";

test("o que está em andamento impede a exclusão", () => {
  expect(deletionBlock({ open_payments: 0, open_refunds: 0 })).toBeUndefined();
  expect(deletionBlock({ open_payments: 1, open_refunds: 0 })).toBe(
    "1 pagamento em aberto",
  );
  expect(deletionBlock({ open_payments: 2, open_refunds: 1 })).toBe(
    "2 pagamentos em aberto e 1 devolução em andamento",
  );
});
test("a exclusão diz o que vai junto", () => {
  const found = { wallets: 3, payments: 1204, sellers: 1 };
  expect(deletionContents(found, "organization")).toBe(
    "3 carteiras, 1.204 pagamentos e 1 vendedor",
  );
  expect(deletionContents(found, "wallet")).toBe(
    "1.204 pagamentos e 1 vendedor",
  );
  expect(
    deletionContents({ wallets: 1, payments: 0, sellers: 0 }, "wallet"),
  ).toBeUndefined();
});
test("o que foi excluído some 30 dias depois", () => {
  expect(erasedAt("2026-12-01T10:00:00Z")).toBe("2026-12-31T10:00:00.000Z");
});

const orgs = [
  { id: "one", name: "Festival" },
  { id: "two", name: "Coletivo" },
];
test("uma carteira pessoal só vai para uma organização", () => {
  const values = (current: string | null) =>
    walletDestinations(current, orgs).map(({ value }) => value);
  expect(values(null)).toEqual(["one", "two"]);
  expect(values("one")).toEqual([ME, "two", MEMBER]);
  expect(walletDestinations(null, [])).toEqual([]);
});
test("a oferta vai para uma pessoa ou para uma organização, nunca as duas", () => {
  expect(offerTo("two", undefined)).toEqual({ organization_id: "two" });
  expect(offerTo(ME, "me-id")).toEqual({ member_id: "me-id" });
  expect(offerTo(MEMBER, "lia")).toEqual({ member_id: "lia" });
});
test("quem recebe é dito com o que se sabe", () => {
  const to = (person: string | null, org: string | null) =>
    receiverText(
      { to_actor_id: person, to_organization_id: org },
      "me-id",
      orgs,
    );
  expect(to("me-id", null)).toBe("você");
  expect(to(null, "one")).toBe("a organização Festival");
  expect(to(null, "gone")).toBe("outra organização");
  expect(to("01a17001-4c1e-7a2b-9f3d-000000007919", null)).toBe(
    "a pessoa 01a17001…7919",
  );
});

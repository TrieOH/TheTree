import { expect, test } from "bun:test";
import {
  readMetadata,
  simulation,
} from "../src/features/testmode/model/simulation";

const form = {
  sellerId: "s",
  amount: "120,50",
  status: "succeeded" as const,
  order: " pedido-1 ",
  group: "",
  metadata: "",
};
const sellers = [{ id: "s", provider: "stripe" }];

test("o metadata é um objeto JSON ou nada", () => {
  expect(readMetadata(" ")).toEqual({});
  expect(readMetadata('{"mesa": 12}')).toEqual({ mesa: 12 });
  for (const text of ["12", "[1]", "null", "{mesa: 12}"])
    expect(readMetadata(text)).toBeUndefined();
});
test("a simulação fica no lado em que a carteira está", () => {
  expect(simulation({ id: "w", sandbox: true }, sellers, form)).toEqual({
    wallet_id: "w",
    seller_id: "s",
    provider: "stripe",
    provider_data: {},
    amount_cents: 12_050,
    currency: "BRL",
    sandbox: true,
    status: "succeeded",
    external_id: "pedido-1",
    group: undefined,
    metadata: undefined,
  });
});
test("sem vendedor, valor ou metadata válido não há o que mandar", () => {
  const send = (part: Partial<typeof form>) =>
    simulation({ id: "w", sandbox: false }, sellers, { ...form, ...part });
  expect(send({ sellerId: "gone" })).toBeUndefined();
  expect(send({ amount: "0" })).toBeUndefined();
  expect(send({ metadata: "[]" })).toBeUndefined();
  expect(send({ group: "g" })?.group).toEqual({ id: "g" });
});

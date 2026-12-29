import { expect, test } from "bun:test";
import { walletInput } from "../src/features/wallets/model/wallet";

test("carteira pessoal usa o nome sem espaços nas pontas e omite a organização", () => {
  expect(walletInput("  Loja  ")).toEqual({ name: "Loja" });
  expect(walletInput("   ")).toBeUndefined();
});
test("carteira da organização envia o escopo selecionado", () => {
  expect(walletInput("Loja", "org1")).toEqual({
    name: "Loja",
    organization_id: "org1",
  });
});

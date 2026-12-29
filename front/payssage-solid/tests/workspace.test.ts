import { expect, test } from "bun:test";
import {
  selectedWallet,
  workspaceSearch,
} from "../src/features/admin/model/workspace";
import { walletsQuery } from "../src/features/admin/api/workspace";

test("seleciona a primeira carteira somente quando não há ID explícito", () => {
  const wallets = [{ id: "one" }, { id: "two" }];
  expect(selectedWallet(wallets)).toBe(wallets[0]);
  expect(selectedWallet(wallets, "two")).toBe(wallets[1]);
  expect(selectedWallet(wallets, "other")).toBeUndefined();
  expect(selectedWallet([])).toBeUndefined();
});
test("o filtro do painel valida os parâmetros de organização e carteira", () => {
  const query = { org: "org1", wallet: "one" };
  expect(workspaceSearch.parse(query)).toEqual(query);
  expect(workspaceSearch.safeParse({ wallet: [] }).success).toBe(false);
});
test("o cache separa carteiras pessoais e de cada organização", () => {
  expect(walletsQuery("org1").queryKey).not.toEqual(walletsQuery().queryKey);
  expect(walletsQuery("org1").queryKey).not.toEqual(
    walletsQuery("org2").queryKey,
  );
});

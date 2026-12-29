import { expect, test } from "bun:test";
import type { Collector } from "@trieoh/payssage-api/schemas";
import {
  collectorChanges,
  collectorForm,
  newCollector,
} from "../src/features/collectors/model/collector";

const saved: Collector = {
  id: "c",
  wallet_id: "w",
  provider: "mercadopago",
  name: "App da casa",
  client_id: "77",
  public_key: "",
  sandbox_client_id: "",
  sandbox_public_key: "",
  enabled: true,
  created_at: "2026-10-01T10:00:00Z",
  redirect_url: "https://api.example/callback",
  webhook_url: "https://api.example/webhook",
  sandbox_webhook_url: "",
};
const filled = {
  ...collectorForm(undefined, "mercadopago"),
  name: " App ",
  client_id: "77",
  client_secret: "s",
  webhook_secret: "w",
};

test("um app novo precisa das credenciais do provedor", () => {
  expect(newCollector(filled)).toEqual({
    provider: "mercadopago",
    name: "App",
    client_id: "77",
    client_secret: "s",
    webhook_secret: "w",
    public_key: "",
    sandbox: undefined,
  });
  expect(newCollector({ ...filled, webhook_secret: " " })).toBeUndefined();
  expect(newCollector({ ...filled, provider: "" })).toBeUndefined();
});
test("no Stripe a chave publicável é obrigatória, também no modo de teste", () => {
  const stripe = { ...filled, provider: "stripe" };
  expect(newCollector(stripe)).toBeUndefined();
  const ready = { ...stripe, public_key: "pk" };
  expect(newCollector(ready)?.public_key).toBe("pk");
  const keys = {
    client_id: "ca",
    client_secret: "sk",
    webhook_secret: "wh",
    public_key: "",
  };
  expect(newCollector({ ...ready, test: true, sandbox: keys })).toBeUndefined();
  expect(
    newCollector({
      ...ready,
      test: true,
      sandbox: { ...keys, public_key: "pk_test" },
    })?.sandbox,
  ).toEqual({
    client_id: "ca",
    client_secret: "sk",
    webhook_secret: "wh",
    public_key: "pk_test",
  });
});
test("editar manda só o que mudou e nunca apaga um segredo", () => {
  const form = collectorForm(saved);
  expect(collectorChanges(saved, form)).toBeUndefined();
  expect(collectorChanges(saved, { ...form, name: "Novo nome" })).toEqual({
    name: "Novo nome",
  });
  expect(collectorChanges(saved, { ...form, client_secret: "novo" })).toEqual({
    client_secret: "novo",
  });
  expect(collectorChanges(saved, { ...form, name: " " })).toBeUndefined();
});

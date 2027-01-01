import { beforeEach, expect, test } from "bun:test";
import { useCreateCollectorForm, useUpdateCollectorForm } from "@gen/forms";
import { configureApiClient } from "@trieoh/api-client";
import { createQueryClient } from "../../../lib/ts/front-core-solid/src/providers/tanstack-query";
import { ruleTexts } from "../src/errors";
import {
  neededFields,
  testKeys,
} from "../src/features/collectors/model/collector";
import { setUpForms } from "../src/shared/lib/forms";

const sent: unknown[] = [];
beforeEach(() => {
  sent.length = 0;
  setUpForms(createQueryClient());
  configureApiClient({
    baseURL: "",
    transport: async (_url, options) => {
      const body = JSON.parse(options.body ?? "{}");
      sent.push(body);
      return { data: body, status: 200, headers: new Headers() } as never;
    },
  });
});
const input = (value: string) => ({ currentTarget: { value } });
const added = {
  walletId: "w",
  provider: "mercadopago",
  name: " App ",
  client_id: "77",
  client_secret: "s",
  webhook_secret: "w",
};
const saved = { id: "c", name: "App da casa", public_key: "pk" };

test("um app novo espera as credenciais do provedor", () => {
  const app = { saved: false, test: false };
  const main = ["name", "client_id", "client_secret", "webhook_secret"];
  expect<string[]>(neededFields("mercadopago", app)).toEqual(main);
  expect<string[]>(neededFields("stripe", app)).toEqual([
    ...main,
    "public_key",
  ]);
  expect(neededFields("stripe", { saved: true, test: true })).toEqual([
    "name",
    "public_key",
    "sandbox.client_id",
    "sandbox.client_secret",
    "sandbox.webhook_secret",
    "sandbox.public_key",
  ]);
});
test("as chaves de teste vão junto, e somem quando desligadas", async () => {
  const form = useCreateCollectorForm(() => added);
  form.set("sandbox", testKeys());
  const secret = form.field("sandbox.client_secret");
  form.field("sandbox.client_id").onInput(input("88"));
  expect(await form.submit()).toBe(false);
  expect(secret.error).toBe(ruleTexts.required);
  secret.onInput(input("t"));
  form.set("sandbox.webhook_secret", "tw");
  expect(await form.submit()).toBe(true);
  const { walletId: _, ...app } = added;
  const main = { ...app, name: "App" };
  const sandbox = { client_id: "88", client_secret: "t", webhook_secret: "tw" };
  expect(sent).toEqual([{ ...main, sandbox }]);
  form.set("sandbox", testKeys());
  form.set("sandbox", undefined);
  await form.submit();
  expect(sent[1]).toEqual(main);
});
test("editar manda só o que mudou e nunca apaga um segredo", async () => {
  const form = useUpdateCollectorForm(() => saved);
  const secret = form.field("client_secret");
  secret.onInput(input("novo"));
  secret.onInput(input(""));
  expect(form.changed()).toBe(false);
  form.field("name").onInput(input("Novo nome"));
  await form.submit();
  expect(sent).toEqual([{ name: "Novo nome" }]);
});
test("apagar a chave pública salva a mudança", async () => {
  const form = useUpdateCollectorForm(() => saved);
  form.field("public_key").onInput(input(""));
  await form.submit();
  expect(sent).toEqual([{ public_key: null }]);
});

import { beforeEach, expect, test } from "bun:test";
import {
  useCreateOrganizationForm,
  useCreateWalletForm,
  useSaveGroupForm,
  useUpdateWalletSettingsForm,
} from "@gen/forms";
import { configureApiClient } from "@trieoh/api-client";
import { createQueryClient } from "../../../lib/ts/front-core-solid/src/providers/tanstack-query";
import { ruleTexts } from "../src/errors";
import { slugHelp } from "../src/features/organizations/model/organization";
import { formErrors, setUpForms } from "../src/shared/lib/forms";
import { listMyAuditLogQuery, listWalletsQuery } from "@gen/queries";
import { auditLog } from "../src/shared/lib/queries";

const client = createQueryClient();
const sent: unknown[] = [];
/** What the API refuses with, by the name of the problem. */
let refuse: string | undefined;
beforeEach(() => {
  sent.length = 0;
  refuse = undefined;
  setUpForms(client);
  configureApiClient({
    baseURL: "",
    transport: async (_url, options) => {
      if (refuse) throw { envelope: { code: 409, error_id: refuse } };
      const body = JSON.parse(options.body ?? "{}");
      sent.push(body);
      return { data: body, status: 200, headers: new Headers() } as never;
    },
  });
});

const wallet = {
  id: "w",
  name: "Loja",
  fee_bps: 250,
  default_deadline_minutes: 30,
  card_attempt_limit: 5,
  refunds_allowed: true,
};
const input = (value: string) => ({ currentTarget: { value } });

test("editar manda só o que mudou", async () => {
  const form = useUpdateWalletSettingsForm(() => wallet);
  expect(form.changed()).toBe(false);
  form.set("fee_bps", 300);
  // An emptied deadline is no deadline.
  form.field("default_deadline_minutes").onInput(input(""));
  form.set("refunds_allowed", false);
  expect(form.changed()).toBe(true);
  expect(await form.submit()).toBe(true);
  expect(sent).toEqual([
    { fee_bps: 300, default_deadline_minutes: null, refunds_allowed: false },
  ]);
});
test("um campo fora da regra da API não é enviado, e o texto é nosso", async () => {
  const form = useUpdateWalletSettingsForm(() => wallet);
  const attempts = form.field("card_attempt_limit");
  attempts.onInput(input("16"));
  form.set("fee_bps", NaN);
  expect(await form.submit()).toBe(false);
  expect(attempts.error).toBe("O máximo é 15.");
  expect(form.error("fee_bps")).toBe(ruleTexts.invalid);
  expect(sent).toEqual([]);
});
test("o que não pode ficar vazio pede para preencher", async () => {
  const form = useUpdateWalletSettingsForm(() => wallet);
  const name = form.field("name");
  const attempts = form.field("card_attempt_limit");
  name.onInput(input(" "));
  attempts.onInput(input(""));
  expect(await form.submit()).toBe(false);
  expect([name.error, attempts.error]).toEqual([
    ruleTexts.required,
    ruleTexts.required,
  ]);
  expect(sent).toEqual([]);
});
test("digitar o ID de um grupo não apaga o nome dele", async () => {
  let groupId = "";
  const form = useSaveGroupForm(() => ({ walletId: "w", groupId }), {
    keepEdits: true,
  });
  form.field("label").onInput(input("Festival"));
  groupId = "festival";
  expect(form.value("label")).toBe("Festival");
  expect(await form.submit()).toBe(true);
  expect(sent).toEqual([{ label: "Festival" }]);
});
test("o identificador da organização segue o contrato do Payssage", async () => {
  const form = useCreateOrganizationForm(() => ({}), {
    rules: { invalid: slugHelp },
  });
  const slug = form.field("slug");
  const valid = (value: string) => {
    slug.onInput(input(value));
    return form.check("slug");
  };
  expect(valid("lab_2026-2")).toBe(true);
  for (const bad of ["a", "-org", "espaço", "ORG", "org_", "x".repeat(40)]) {
    expect(valid(bad)).toBe(false);
    expect(slug.error).toBe(slugHelp);
  }
});
test("o erro da API aparece no campo dele", async () => {
  const form = useCreateOrganizationForm(() => ({}));
  const slug = form.field("slug");
  form.field("name").onInput(input("Equipe"));
  slug.onInput(input("equipe"));
  refuse = "org-slug-taken";
  expect(await form.submit()).toBe(false);
  expect(slug.error).toBe("Este identificador já está em uso.");
  expect(form.failure()).toBeUndefined();
});
test("um erro sem campo aparece no formulário, com o texto da página", async () => {
  const form = useCreateWalletForm(() => ({}), {
    errors: formErrors("Não foi possível criar.", {
      "insufficient-role": "Aqui você não pode.",
    }),
  });
  form.field("name").onInput(input(" Loja "));
  refuse = "insufficient-role";
  await form.submit();
  expect(form.failure()).toBe("Aqui você não pode.");
  refuse = "a-new-problem";
  await form.submit();
  expect(form.failure()).toBe("Não foi possível criar.");
  refuse = undefined;
  await form.submit();
  expect(sent).toEqual([{ name: "Loja" }]);
});
test("salvar só envelhece a auditoria", async () => {
  const mine = listMyAuditLogQuery({}).queryKey;
  const wallets = listWalletsQuery({}).queryKey;
  client.setQueryData(mine, []);
  client.setQueryData(wallets, []);
  const form = useCreateWalletForm(() => ({}), { refresh: auditLog });
  form.field("name").onInput(input("Loja"));
  await form.submit();
  const old = (key: readonly unknown[]) =>
    client.getQueryState(key)?.isInvalidated;
  expect(old(mine)).toBe(true);
  expect(old(wallets)).toBe(false);
});

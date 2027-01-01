import { createSchema, Schema } from "@trieoh/front-core-solid/effect-schema";
import type { Collector } from "@trieoh/payssage-api/schemas";

export const collectorSearch = createSchema(
  Schema.Struct({ app: Schema.optional(Schema.String) }),
);

/** The keys of an app, for real payments or for the provider's own test mode. */
export const keyFields = [
  "client_id",
  "client_secret",
  "webhook_secret",
  "public_key",
] as const;
export type KeyField = (typeof keyFields)[number];
export const isSecret = (field: KeyField) =>
  field === "client_secret" || field === "webhook_secret";

/** The test keys to start with, which are all sent together or not at all. */
export const testKeys = (collector?: Collector) => ({
  client_id: collector?.sandbox_client_id ?? "",
  client_secret: "",
  webhook_secret: "",
  public_key: collector?.sandbox_public_key ?? "",
});

/** Stripe has a separate test mode and a public key per app. */
export const needsAllKeys = (provider: string) => provider === "stripe";

const words: Record<
  string,
  Record<KeyField, { label: string; hint: string }>
> = {
  stripe: {
    client_id: {
      label: "Client ID",
      hint: "Do Connect da sua plataforma. Começa com ca_.",
    },
    client_secret: {
      label: "Chave secreta",
      hint: "A chave secreta da plataforma. Começa com sk_.",
    },
    webhook_secret: {
      label: "Segredo do webhook",
      hint: "O que assina os webhooks da plataforma. Começa com whsec_.",
    },
    public_key: {
      label: "Chave publicável",
      hint: "A chave pública da plataforma. Começa com pk_.",
    },
  },
};
const plain: Record<KeyField, { label: string; hint: string }> = {
  client_id: {
    label: "Client ID",
    hint: "Nas credenciais de produção do app.",
  },
  client_secret: {
    label: "Client secret",
    hint: "Ao lado do client ID, nas credenciais de produção.",
  },
  webhook_secret: {
    label: "Assinatura secreta do webhook",
    hint: "Na página de webhooks do app.",
  },
  public_key: {
    label: "Chave pública (opcional)",
    hint: "Para formulários de cartão do seu app.",
  },
};
export const keyWords = (provider: string, field: KeyField) =>
  (words[provider] ?? plain)[field];

/**
 * Whether a key has to be filled in. With the app saved, its client ID never
 * changes and an empty secret keeps the one there is.
 */
export const needsKey = (provider: string, field: KeyField, saved: boolean) =>
  field === "public_key" ? needsAllKeys(provider) : !saved;

/** Every field the form waits for. */
export const neededFields = (
  provider: string,
  { saved, test }: { saved: boolean; test: boolean },
) => [
  "name" as const,
  ...keyFields.filter((field) => needsKey(provider, field, saved)),
  ...keyFields
    .filter((field) => test && needsKey(provider, field, false))
    .map((field) => `sandbox.${field}` as const),
];

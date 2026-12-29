import {
  createSchema,
  minLength,
  refine,
  Schema,
} from "@trieoh/front-core-solid/effect-schema";
import type {
  Collector,
  CreateCollectorRequest,
  UpdateCollectorRequest,
} from "@trieoh/payssage-api/schemas";
import { changesTo } from "@/shared/lib/changes";

export const collectorSearch = createSchema(
  Schema.Struct({ app: Schema.optional(Schema.String) }),
);

/** The keys of an app, for real payments or for the provider's own test mode. */
export interface KeysForm {
  client_id: string;
  client_secret: string;
  webhook_secret: string;
  public_key: string;
}
export type KeyField = keyof KeysForm;
export interface CollectorForm extends KeysForm {
  provider: string;
  name: string;
  /** Has the test keys filled in too. */
  test: boolean;
  sandbox: KeysForm;
}

const noKeys: KeysForm = {
  client_id: "",
  client_secret: "",
  webhook_secret: "",
  public_key: "",
};
/** The secrets start empty, since the API never says them again. */
export const collectorForm = (
  collector?: Collector,
  provider = "",
): CollectorForm => ({
  ...noKeys,
  provider: collector?.provider ?? provider,
  name: collector?.name ?? "",
  client_id: collector?.client_id ?? "",
  public_key: collector?.public_key ?? "",
  test: false,
  sandbox: {
    ...noKeys,
    client_id: collector?.sandbox_client_id ?? "",
    public_key: collector?.sandbox_public_key ?? "",
  },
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

const filled = Schema.Trim.pipe(minLength(1));
const allKeys = Schema.Struct({
  client_id: filled,
  client_secret: filled,
  webhook_secret: filled,
  public_key: Schema.Trim,
});
/** The test keys are all sent together, or not at all. */
const app = {
  provider: filled,
  name: filled,
  sandbox: Schema.optional(allKeys),
};
type PublicKey = { readonly public_key: string };
const hasPublicKeys = refine<
  PublicKey & { readonly provider: string; readonly sandbox?: PublicKey }
>(
  ({ provider, public_key, sandbox }) =>
    !needsAllKeys(provider) ||
    Boolean(public_key && (!sandbox || sandbox.public_key)),
);
const addedApp = createSchema(
  Schema.Struct({ ...app, ...allKeys.fields }).pipe(hasPublicKeys),
);
/** The client ID never changes, and an empty secret keeps the saved one. */
const editedApp = createSchema(
  Schema.Struct({
    ...app,
    client_secret: Schema.Trim,
    webhook_secret: Schema.Trim,
    public_key: Schema.Trim,
  }).pipe(hasPublicKeys),
);
const typed = (form: CollectorForm) => ({
  ...form,
  sandbox: form.test ? form.sandbox : undefined,
});

/** What to send to add the app. Nothing while something is missing. */
export function newCollector(
  form: CollectorForm,
): CreateCollectorRequest | undefined {
  const read = addedApp.safeParse(typed(form));
  return read.success ? read.data : undefined;
}

/** Only what changed. Nothing while something is missing. */
export function collectorChanges(
  { name, provider, public_key }: Collector,
  form: CollectorForm,
): UpdateCollectorRequest | undefined {
  const read = editedApp.safeParse(typed({ ...form, provider }));
  if (!read.success) return undefined;
  return changesTo(
    {
      name,
      provider,
      public_key,
      client_secret: "",
      webhook_secret: "",
      sandbox: undefined,
    },
    read.data,
  );
}

export const collectorProblems = {
  "collector-credentials":
    "O provedor não reconhece esse client ID com essa chave. Copie os dois de novo da página do app.",
  "collector-exists": "Esta carteira já tem esse app. Edite o que já existe.",
  "collector-enabled":
    "Outro app foi ativado agora mesmo. Confira a lista antes de escolher.",
  "collector-key-mode":
    "Uma chave de teste está no lugar de uma real, ou o contrário.",
  "unsupported-provider": "O Payssage não aceita esse provedor.",
  "provider-unauthorized": "O provedor não aceitou essas credenciais.",
  "provider-unavailable":
    "O provedor não respondeu. Tente de novo em alguns minutos.",
  "provider-request-failed":
    "O provedor não respondeu. Tente de novo em alguns minutos.",
  "provider-rate-limited":
    "O provedor pediu para esperar. Tente de novo em alguns minutos.",
};

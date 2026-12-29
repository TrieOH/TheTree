import type { Collector, Wallet } from "@trieoh/payssage-api/schemas";
import { useQuery } from "@trieoh/front-core-solid";
import { InputLabel, Switch } from "@trieoh/ui-solid";
import { createSignal, createUniqueId, For, Show, untrack } from "solid-js";
import Plug from "~icons/lucide/plug";
import { accessInput, AccessSelect } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { providersQuery } from "@/features/sellers/api";
import { providerName } from "@/shared/lib/providers";
import { act, ask } from "@/shared/lib/act";
import { useCreateCollector, useUpdateCollector } from "../api";
import {
  collectorChanges,
  collectorForm,
  collectorProblems,
  keyWords,
  needsAllKeys,
  newCollector,
  type CollectorForm,
  type KeyField,
  type KeysForm,
} from "../model/collector";

const fields: KeyField[] = [
  "client_id",
  "client_secret",
  "webhook_secret",
  "public_key",
];
const secrets: KeyField[] = ["client_secret", "webhook_secret"];

/** The fields of one side of the app. What is saved and can't change is left out. */
function Keys(props: {
  provider: string;
  keys: KeysForm;
  /** The app is saved already, so an empty secret keeps the one there is. */
  saved?: boolean;
  disabled: boolean;
  onChange: (part: Partial<KeysForm>) => void;
}) {
  const shown = () =>
    fields.filter((field) => !(props.saved && field === "client_id"));
  return (
    <For each={shown()}>
      {(field) => {
        const secret = secrets.includes(field);
        return (
          <InputLabel
            {...accessInput}
            label={keyWords(props.provider, field).label}
            type={secret ? "password" : "text"}
            autocomplete="off"
            maxlength={field === "client_id" ? 200 : 500}
            required={
              !(props.saved && secret) &&
              (field !== "public_key" || needsAllKeys(props.provider))
            }
            hint={
              props.saved && secret
                ? "Deixe vazio para manter o que está salvo."
                : keyWords(props.provider, field).hint
            }
            value={props.keys[field]}
            disabled={props.disabled}
            onInput={(event) =>
              props.onChange({ [field]: event.currentTarget.value })
            }
          />
        );
      }}
    </For>
  );
}

/** Adds a provider app, or changes the one it is given. */
export function CollectorDialog(props: {
  wallet: Wallet;
  collector?: Collector;
  close: () => void;
  onSaved: (collector: Collector) => void;
}) {
  const saved = untrack(() => props.collector);
  const providers = useQuery(providersQuery);
  const create = useCreateCollector(props.wallet);
  const update = useUpdateCollector(saved?.id ?? "");
  const pending = () => create.result().isPending || update.result().isPending;
  const [typed, setTyped] = createSignal(collectorForm(saved));
  const [error, setError] = createSignal("");
  const testId = createUniqueId();
  /** With one provider there is nothing to choose. */
  const only = () => {
    const [first, ...others] = providers().data ?? [];
    return first && !others.length ? first.provider : "";
  };
  const form = (): CollectorForm => ({
    ...typed(),
    provider: typed().provider || only(),
  });
  const change = (part: Partial<CollectorForm>) => {
    setTyped((all) => ({ ...all, ...part }));
    setError("");
  };
  const input = () => (saved ? undefined : newCollector(form()));
  const changes = () => (saved ? collectorChanges(saved, form()) : undefined);
  async function submit() {
    const added = input();
    const changed = changes();
    if (!added && !changed) return;
    setError("");
    await act(
      ask(
        () =>
          added ? create.mutateAsync(added) : update.mutateAsync(changed ?? {}),
        "Não foi possível salvar. Tente de novo.",
        collectorProblems,
      ),
      {
        done: saved ? "App salvo." : "App cadastrado.",
        after: props.onSaved,
        onProblem: setError,
      },
    );
  }
  return (
    <FormDialog
      title={saved ? "Editar app" : "Novo app do provedor"}
      description={
        saved
          ? `${providerName(saved.provider)}, client ID ${saved.client_id}`
          : "O app que você criou no site do provedor. É ele que recebe a sua taxa."
      }
      icon={<Plug />}
      submitLabel={saved ? "Salvar" : "Cadastrar app"}
      pendingLabel="Conferindo no provedor…"
      pending={pending()}
      error={error()}
      disabled={!input() && !changes()}
      close={props.close}
      onSubmit={() => void submit()}
    >
      <Show when={!saved}>
        <AccessSelect
          caption="Provedor"
          searchable={false}
          required
          disabled={pending()}
          value={form().provider}
          options={(providers().data ?? []).map(({ provider }) => ({
            value: provider,
            label: providerName(provider),
          }))}
          onChange={(provider) =>
            change({ provider, test: needsAllKeys(provider) })
          }
        />
      </Show>
      <Show when={form().provider}>
        <InputLabel
          {...accessInput}
          label="Nome"
          required
          maxlength={100}
          hint="Só para você reconhecer o app aqui."
          value={form().name}
          disabled={pending()}
          onInput={(event) => change({ name: event.currentTarget.value })}
        />
        <Keys
          provider={form().provider}
          keys={form()}
          saved={Boolean(saved)}
          disabled={pending()}
          onChange={change}
        />
        <div class="flex items-center justify-between gap-4 border-t border-border pt-4">
          <label for={testId} class="min-w-0">
            <span class="font-medium">
              {saved?.sandbox_client_id
                ? "Trocar as chaves de teste"
                : "Chaves de teste"}
            </span>
            <span class="mt-0.5 block text-[13px] text-muted-foreground">
              {needsAllKeys(form().provider)
                ? `Carteiras em sandbox usam o modo de teste do ${providerName(form().provider)}.`
                : `O ${providerName(form().provider)} testa com as chaves de cima, então pode deixar desligado.`}
            </span>
          </label>
          <Switch
            id={testId}
            checked={form().test}
            disabled={pending()}
            onChange={(test) => change({ test })}
          />
        </div>
        <Show when={form().test}>
          <Keys
            provider={form().provider}
            keys={form().sandbox}
            disabled={pending()}
            onChange={(part) =>
              change({ sandbox: { ...form().sandbox, ...part } })
            }
          />
        </Show>
      </Show>
    </FormDialog>
  );
}

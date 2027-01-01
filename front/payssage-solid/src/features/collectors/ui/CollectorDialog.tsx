import type { Form } from "@gen/forms";
import type {
  Collector,
  CreateCollectorRequest,
  Wallet,
} from "@trieoh/payssage-api/schemas";
import { useQuery } from "@trieoh/front-core-solid";
import { InputLabel, Switch, toast } from "@trieoh/ui-solid";
import { createUniqueId, For, Show, untrack } from "solid-js";
import Plug from "~icons/lucide/plug";
import { accessInput, AccessSelect } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { providersQuery } from "@/features/sellers/api";
import { filled } from "@/shared/lib/forms";
import { providerName } from "@/shared/lib/providers";
import { useCollectorForm } from "../api";
import {
  isSecret,
  keyFields,
  keyWords,
  neededFields,
  needsAllKeys,
  needsKey,
  testKeys,
} from "../model/collector";

/** The fields of one side of the app. What is saved and can't change is left out. */
function Keys(props: {
  form: Form<CreateCollectorRequest>;
  provider: string;
  /** The ones of the provider's test mode. */
  test?: boolean;
  /** The app is saved already, so an empty secret keeps the one there is. */
  saved?: boolean;
}) {
  const inside = untrack(() => (props.test ? "sandbox." : ""));
  const shown = () =>
    keyFields.filter((field) => !(props.saved && field === "client_id"));
  return (
    <For each={shown()}>
      {(field) => (
        <InputLabel
          {...accessInput}
          label={keyWords(props.provider, field).label}
          type={isSecret(field) ? "password" : "text"}
          autocomplete="off"
          maxlength={field === "client_id" ? 200 : 500}
          required={needsKey(props.provider, field, Boolean(props.saved))}
          hint={
            props.saved && isSecret(field)
              ? "Deixe vazio para manter o que está salvo."
              : keyWords(props.provider, field).hint
          }
          disabled={props.form.saving()}
          {...props.form.field(`${inside}${field}`)}
        />
      )}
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
  /** With one provider there is nothing to choose. */
  const only = () => {
    const [first, ...others] = providers().data ?? [];
    return first && !others.length ? first.provider : undefined;
  };
  const form = useCollectorForm(
    untrack(() => props.wallet),
    saved,
    only,
    (collector) => {
      toast.success(saved ? "App salvo." : "App cadastrado.");
      props.onSaved(collector);
    },
  );
  const provider = () => saved?.provider ?? form.value("provider");
  const test = () => Boolean(form.value("sandbox"));
  const setTest = (on: boolean) =>
    form.set("sandbox", on ? testKeys(saved) : undefined);
  const ready = () =>
    form.changed() &&
    filled(
      provider(),
      ...neededFields(provider(), { saved: Boolean(saved), test: test() }).map(
        (name) => form.value(name),
      ),
    );
  const testId = createUniqueId();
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
      pending={form.saving()}
      error={form.failure()}
      disabled={!ready()}
      close={props.close}
      onSubmit={() => void form.submit()}
    >
      <Show when={!saved}>
        <AccessSelect
          caption="Provedor"
          searchable={false}
          required
          disabled={form.saving()}
          value={provider()}
          options={(providers().data ?? []).map((item) => ({
            value: item.provider,
            label: providerName(item.provider),
          }))}
          onChange={(chosen) => {
            form.set("provider", chosen);
            setTest(needsAllKeys(chosen));
          }}
        />
      </Show>
      <Show when={provider()}>
        <InputLabel
          {...accessInput}
          label="Nome"
          required
          maxlength={100}
          hint="Só para você reconhecer o app aqui."
          disabled={form.saving()}
          {...form.field("name")}
        />
        <Keys form={form} provider={provider()} saved={Boolean(saved)} />
        <div class="flex items-center justify-between gap-4 border-t border-border pt-4">
          <label for={testId} class="min-w-0">
            <span class="font-medium">
              {saved?.sandbox_client_id
                ? "Trocar as chaves de teste"
                : "Chaves de teste"}
            </span>
            <span class="mt-0.5 block text-[13px] text-muted-foreground">
              {needsAllKeys(provider())
                ? `Carteiras em sandbox usam o modo de teste do ${providerName(provider())}.`
                : `O ${providerName(provider())} testa com as chaves de cima, então pode deixar desligado.`}
            </span>
          </label>
          <Switch
            id={testId}
            checked={test()}
            disabled={form.saving()}
            onChange={setTest}
          />
        </div>
        <Show when={test()}>
          <Keys form={form} provider={provider()} test />
        </Show>
      </Show>
    </FormDialog>
  );
}

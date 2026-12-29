import type { Wallet, WebhookEndpoint } from "@trieoh/payssage-api/schemas";
import { Checkbox, InputLabel } from "@trieoh/ui-solid";
import { createSignal, For, Show } from "solid-js";
import Webhook from "~icons/lucide/webhook";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { act, ask } from "@/shared/lib/act";
import { useChangeEndpoint, useCreateEndpoint } from "../api";
import { endpointInput, eventGroups } from "../model/webhooks";

const problems = {
  "webhook-url-not-allowed":
    "Esse endereço não pode ser usado. Use um endereço público com https.",
};

/** Creates an endpoint, or changes the one it is given. */
export function EndpointDialog(props: {
  wallet: Wallet;
  endpoint?: WebhookEndpoint;
  close: () => void;
  onSaved: (id: string) => void;
}) {
  const create = useCreateEndpoint(props.wallet);
  const change = useChangeEndpoint(props.endpoint?.id ?? "");
  const pending = () => create.result().isPending || change.result().isPending;
  const [name, setName] = createSignal(props.endpoint?.name ?? "");
  const [url, setUrl] = createSignal(props.endpoint?.url ?? "");
  const [events, setEvents] = createSignal<string[]>(
    props.endpoint?.event_types ?? [],
  );
  const [error, setError] = createSignal("");
  // An app may have asked for single events, which have no checkbox here.
  const single = (props.endpoint?.event_types ?? []).filter(
    (type) => !eventGroups.some((group) => group.value === type),
  );
  const input = () => endpointInput.safeParse({ name: name(), url: url() });
  const badUrl = () =>
    url().trim() !== "" &&
    !endpointInput.safeParse({ name: "-", url: url() }).success;
  async function submit() {
    const parsed = input();
    if (!parsed.success) return;
    setError("");
    const body = { ...parsed.data, event_types: events() };
    await act(
      ask(
        () =>
          props.endpoint ? change.mutateAsync(body) : create.mutateAsync(body),
        "Não foi possível salvar. Tente de novo.",
        problems,
      ),
      {
        done: props.endpoint ? "Endpoint salvo." : "Endpoint criado.",
        after: ({ id }) => props.onSaved(id),
        onProblem: setError,
      },
    );
  }
  return (
    <FormDialog
      title={props.endpoint ? "Editar endpoint" : "Novo endpoint"}
      description="O endereço do seu app que recebe os eventos desta carteira."
      icon={<Webhook />}
      submitLabel={props.endpoint ? "Salvar" : "Criar endpoint"}
      pendingLabel="Salvando…"
      pending={pending()}
      disabled={!input().success}
      close={props.close}
      onSubmit={() => void submit()}
    >
      <InputLabel
        {...accessInput}
        label="Nome"
        required
        placeholder="Ex.: Servidor de produção"
        value={name()}
        disabled={pending()}
        onInput={(event) => setName(event.currentTarget.value)}
      />
      <InputLabel
        {...accessInput}
        label="URL"
        type="url"
        required
        placeholder="https://exemplo.com/webhooks/payssage"
        value={url()}
        disabled={pending()}
        error={
          error() ||
          (badUrl() ? "Escreva o endereço inteiro, com https://." : undefined)
        }
        onInput={(event) => {
          setUrl(event.currentTarget.value);
          setError("");
        }}
      />
      <fieldset class="space-y-2">
        <legend class="font-medium">Eventos</legend>
        <p class="text-[13px] text-muted-foreground">
          Sem nenhum marcado, o endpoint recebe todos.
        </p>
        <div class="grid grid-cols-2 gap-x-4 gap-y-2 pt-1">
          <For each={eventGroups}>
            {(group) => (
              <Checkbox
                variant="plain"
                size="sm"
                position="left"
                label={group.label}
                checked={events().includes(group.value)}
                disabled={pending()}
                onChange={(checked) =>
                  setEvents((all) =>
                    checked
                      ? [...all, group.value]
                      : all.filter((type) => type !== group.value),
                  )
                }
              />
            )}
          </For>
        </div>
        <Show when={single.length}>
          <p class="text-[13px] text-muted-foreground">
            Também recebe:{" "}
            <span class="font-mono text-foreground">{single.join(", ")}</span>
          </p>
        </Show>
      </fieldset>
    </FormDialog>
  );
}

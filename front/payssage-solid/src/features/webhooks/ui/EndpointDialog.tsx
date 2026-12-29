import type { Wallet, WebhookEndpoint } from "@trieoh/payssage-api/schemas";
import { Checkbox, InputLabel, toast } from "@trieoh/ui-solid";
import { For, Show, untrack } from "solid-js";
import Webhook from "~icons/lucide/webhook";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { filled } from "@/shared/lib/forms";
import { useEndpointForm } from "../api";
import { eventGroups, isWebAddress } from "../model/webhooks";

/** Creates an endpoint, or changes the one it is given. */
export function EndpointDialog(props: {
  wallet: Wallet;
  endpoint?: WebhookEndpoint;
  close: () => void;
  onSaved: (id: string) => void;
}) {
  const { wallet, endpoint } = untrack(() => ({
    wallet: props.wallet,
    endpoint: props.endpoint,
  }));
  const form = useEndpointForm(wallet, endpoint, (id) => {
    toast.success(endpoint ? "Endpoint salvo." : "Endpoint criado.");
    props.onSaved(id);
  });
  const name = form.field("name");
  const url = form.field("url");
  const events = () => form.value("event_types") ?? [];
  // An app may have asked for single events, which have no checkbox here.
  const single = (endpoint?.event_types ?? []).filter(
    (type) => !eventGroups.some((group) => group.value === type),
  );
  const badUrl = () =>
    filled(form.value("url")) && !isWebAddress(url.value.trim());
  const ready = () =>
    filled(form.value("name"), form.value("url")) &&
    !badUrl() &&
    (!endpoint || form.changed());
  return (
    <FormDialog
      title={endpoint ? "Editar endpoint" : "Novo endpoint"}
      description="O endereço do seu app que recebe os eventos desta carteira."
      icon={<Webhook />}
      submitLabel={endpoint ? "Salvar" : "Criar endpoint"}
      pendingLabel="Salvando…"
      pending={form.saving()}
      error={form.failure()}
      disabled={!ready()}
      close={props.close}
      onSubmit={() => void form.submit()}
    >
      <InputLabel
        {...accessInput}
        label="Nome"
        required
        placeholder="Ex.: Servidor de produção"
        disabled={form.saving()}
        {...name}
      />
      <InputLabel
        {...accessInput}
        label="URL"
        type="url"
        required
        placeholder="https://exemplo.com/webhooks/payssage"
        disabled={form.saving()}
        {...url}
        error={
          url.error ??
          (badUrl() ? "Escreva o endereço inteiro, com https://." : undefined)
        }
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
                disabled={form.saving()}
                onChange={(checked) =>
                  form.set(
                    "event_types",
                    checked
                      ? [...events(), group.value]
                      : events().filter((type) => type !== group.value),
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

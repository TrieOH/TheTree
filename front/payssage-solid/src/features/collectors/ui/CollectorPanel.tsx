import type { Collector } from "@trieoh/payssage-api/schemas";
import { Button, CopyButton } from "@trieoh/ui-solid";
import { createSignal, For, Show } from "solid-js";
import Pencil from "~icons/lucide/pencil";
import Power from "~icons/lucide/power";
import { dateText } from "@/shared/lib/dates";
import { providerName } from "@/shared/lib/providers";
import { Fact } from "@/shared/ui/Fact";
import { SectionHeader } from "@/shared/ui/SectionHeader";
import { needsAllKeys } from "../model/collector";
import { EnableDialog } from "./EnableDialog";

/** The addresses the app needs to have at the provider for payments to work. */
function Addresses(props: { collector: Collector }) {
  const addresses = () =>
    [
      {
        label: "Endereço de retorno",
        text: "Para onde o vendedor volta depois de autorizar.",
        url: props.collector.redirect_url,
      },
      {
        label: "Endereço de webhook",
        text: "Por onde o provedor avisa que um pagamento mudou.",
        url: props.collector.webhook_url,
      },
      {
        label: "Webhook do modo de teste",
        text: "O mesmo, para as carteiras em sandbox.",
        url: props.collector.sandbox_webhook_url,
      },
    ].filter(({ url }) => url);
  return (
    <section class="mt-6">
      <SectionHeader
        title={`Para colar no ${providerName(props.collector.provider)}`}
        description="Sem esses endereços no app, ninguém conecta e os pagamentos não atualizam."
      />
      <ul class="divide-y divide-border rounded-xl border border-border bg-card">
        <For each={addresses()} keyed={({ label }) => label}>
          {(address) => (
            <li class="grid gap-x-6 gap-y-2 px-4 py-3 text-sm sm:grid-cols-[15rem_minmax(0,1fr)] sm:items-center">
              <div>
                <p class="font-medium">{address().label}</p>
                <p class="mt-0.5 text-[13px] text-muted-foreground">
                  {address().text}
                </p>
              </div>
              <div class="flex min-w-0 items-center gap-1 rounded-lg border border-border bg-code py-1 pr-1 pl-3">
                <code
                  class="min-w-0 flex-1 truncate font-mono text-[13px] select-all"
                  title={address().url}
                >
                  {address().url}
                </code>
                <CopyButton
                  text={() => address().url}
                  label={`Copiar ${address().label.toLowerCase()}`}
                />
              </div>
            </li>
          )}
        </For>
      </ul>
    </section>
  );
}

/** One provider app: whether it is on, its public data and its addresses. */
export function CollectorPanel(props: {
  collector: Collector;
  onEdit: () => void;
}) {
  const [asking, setAsking] = createSignal(false);
  const mono = (text: string) => (
    <span class="font-mono text-[13px]" title={text}>
      {text}
    </span>
  );
  return (
    <section>
      <SectionHeader
        title={props.collector.name}
        description={
          props.collector.enabled
            ? "Os novos pagamentos desta carteira passam por aqui."
            : "Só termina e devolve os pagamentos que começaram nele."
        }
      >
        <div class="flex items-center gap-2">
          <Button size="sm" variant="outline" onClick={() => props.onEdit()}>
            <Pencil class="size-4" />
            Editar
          </Button>
          <Show when={!props.collector.enabled}>
            <Button size="sm" onClick={() => setAsking(true)}>
              <Power class="size-4" />
              Ativar
            </Button>
          </Show>
        </div>
      </SectionHeader>
      <dl class="rounded-xl border border-border bg-card px-4 py-2">
        <Fact label="Provedor">{providerName(props.collector.provider)}</Fact>
        <Fact label="Client ID" copy={props.collector.client_id}>
          {mono(props.collector.client_id)}
        </Fact>
        <Show when={props.collector.public_key}>
          {(key) => (
            <Fact label="Chave pública" copy={key()}>
              {mono(key())}
            </Fact>
          )}
        </Show>
        <Show
          when={props.collector.sandbox_client_id}
          fallback={
            <Show when={needsAllKeys(props.collector.provider)}>
              <Fact label="Modo de teste">
                Sem chaves. Carteiras em sandbox não vendem.
              </Fact>
            </Show>
          }
        >
          {(id) => (
            <Fact label="Client ID de teste" copy={id()}>
              {mono(id())}
            </Fact>
          )}
        </Show>
        <Fact label="Segredos">Guardados e cobertos</Fact>
        <Fact label="Cadastrado em">{dateText(props.collector.created_at)}</Fact>
      </dl>
      <Addresses collector={props.collector} />
      <Show when={asking()}>
        <EnableDialog
          collector={props.collector}
          close={() => setAsking(false)}
        />
      </Show>
    </section>
  );
}

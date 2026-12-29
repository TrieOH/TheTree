import { Link, useSearch } from "@tanstack/solid-router";
import type { Wallet, WebhookEndpoint } from "@trieoh/payssage-api/schemas";
import { Button, EmptyState, Tabs } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import Plus from "~icons/lucide/plus";
import Webhook from "~icons/lucide/webhook";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { PickEntry, PickList, pickLink } from "@/features/admin/shell/PickList";
import { QueryState } from "@/features/admin/shell/QueryState";
import { StatusText } from "@/shared/ui/StatusText";
import { useChangeSearch } from "@/shared/lib/use-change-search";
import { useEndpoints, useFailingEndpoints } from "../api";
import { eventsText } from "../model/webhooks";
import { EndpointDialog } from "./EndpointDialog";
import { EndpointPanel } from "./EndpointPanel";
import { Events } from "./Events";

function EndpointLink(props: {
  endpoint: WebhookEndpoint;
  /** It didn't get the last thing sent to it. */
  failing: boolean;
  open: boolean;
}) {
  const { search } = useConsoleWorkspace();
  const events = () => eventsText(props.endpoint.event_types);
  return (
    <Link
      to="/admin/webhooks"
      search={{ ...search(), endpoint: props.endpoint.id }}
      resetScroll={false}
      aria-current={props.open ? "true" : undefined}
      class={pickLink(props.open)}
    >
      <PickEntry icon={Webhook} name={props.endpoint.name} open={props.open}>
        <Show
          when={!props.endpoint.paused}
          fallback={
            <StatusText tone="off" class="shrink-0">
              Pausado
            </StatusText>
          }
        >
          <StatusText tone={props.failing ? "bad" : "good"} class="shrink-0">
            {props.failing ? "Falhando" : "Ativo"}
          </StatusText>
        </Show>
        <span aria-hidden="true">·</span>
        <span class="truncate" title={events()}>
          {events()}
        </span>
      </PickEntry>
    </Link>
  );
}

const views = [
  { id: "endpoints", label: "Endpoints" },
  { id: "events", label: "Eventos" },
] as const;

export function Webhooks(props: { wallet: Wallet }) {
  const { may } = useConsoleWorkspace();
  const search = useSearch({ from: "/admin/webhooks" });
  const change = useChangeSearch(search);
  const query = useEndpoints(props.wallet);
  const failing = useFailingEndpoints(props.wallet);
  const [editing, setEditing] = createSignal<{ endpoint?: WebhookEndpoint }>();
  const create = () => setEditing({});
  const events = () => search().view === "events";
  const endpoints = () => query().data ?? [];
  const opened = () =>
    endpoints().find((item) => item.id === search().endpoint) ?? endpoints()[0];
  return (
    <>
      <Tabs
        class="mb-5"
        ariaLabel="Endpoints ou eventos"
        items={views}
        value={events() ? "events" : "endpoints"}
        onChange={(view) =>
          change({ view: view === "events" ? view : undefined })
        }
      />
      <Show
        when={!events()}
        fallback={
          <Events
            wallet={props.wallet}
            type={search().event}
            onType={(event) => change({ event })}
          />
        }
      >
        <QueryState
          query={query()}
          noun="os endpoints"
          empty={!endpoints().length}
          emptyState={
            <EmptyState
              glow={false}
              icon={<Webhook class="size-6 text-ink" />}
              title="Nenhum endpoint nesta carteira"
              description="Cadastre um endereço do seu app para saber na hora quando um pagamento muda."
              action={
                <Show when={may("admin")}>
                  <Button onClick={create}>
                    <Plus class="size-4" />
                    Novo endpoint
                  </Button>
                </Show>
              }
            />
          }
        >
          <PickList
            items={endpoints()}
            noun="endpoints"
            createAction={
              may("admin")
                ? { label: "Novo endpoint", onClick: create }
                : undefined
            }
            item={(endpoint) => (
              <EndpointLink
                endpoint={endpoint}
                failing={
                  failing().data?.some(({ id }) => id === endpoint.id) ?? false
                }
                open={endpoint.id === opened()?.id}
              />
            )}
          >
            <Show when={opened()?.id} keyed>
              {(_id) => (
                <Show when={opened()}>
                  {(endpoint) => (
                    <EndpointPanel
                      wallet={props.wallet}
                      endpoint={endpoint()}
                      status={search().status}
                      onStatus={(status) => change({ status })}
                      onEdit={() => setEditing({ endpoint: endpoint() })}
                    />
                  )}
                </Show>
              )}
            </Show>
          </PickList>
        </QueryState>
      </Show>
      <Show when={editing()} keyed>
        {(edit) => (
          <EndpointDialog
            wallet={props.wallet}
            endpoint={edit.endpoint}
            close={() => setEditing(undefined)}
            onSaved={(endpoint) => {
              setEditing(undefined);
              change({ endpoint });
            }}
          />
        )}
      </Show>
    </>
  );
}

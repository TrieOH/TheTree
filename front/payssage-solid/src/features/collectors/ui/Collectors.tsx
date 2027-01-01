import { Link, useNavigate, useSearch } from "@tanstack/solid-router";
import type { Collector, Wallet } from "@trieoh/payssage-api/schemas";
import { Button, EmptyState } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import Plug from "~icons/lucide/plug";
import Plus from "~icons/lucide/plus";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { PickEntry, PickList, pickLink } from "@/features/admin/shell/PickList";
import { QueryState } from "@/features/admin/shell/QueryState";
import { providerName } from "@/shared/lib/providers";
import { StatusText } from "@/shared/ui/StatusText";
import { useCollectors } from "../api";
import { CollectorDialog } from "./CollectorDialog";
import { CollectorPanel } from "./CollectorPanel";

function CollectorLink(props: { collector: Collector; open: boolean }) {
  const { search } = useConsoleWorkspace();
  return (
    <Link
      to="/admin/collectors"
      search={{ ...search(), app: props.collector.id }}
      resetScroll={false}
      aria-current={props.open ? "true" : undefined}
      class={pickLink(props.open)}
    >
      <PickEntry icon={Plug} name={props.collector.name} open={props.open}>
        <StatusText
          tone={props.collector.enabled ? "good" : "off"}
          class="shrink-0"
        >
          {props.collector.enabled ? "Ativo" : "Desligado"}
        </StatusText>
        <span aria-hidden="true">·</span>
        <span class="truncate">{providerName(props.collector.provider)}</span>
      </PickEntry>
    </Link>
  );
}

export function Collectors(props: { wallet: Wallet }) {
  const { search: workspace } = useConsoleWorkspace();
  const search = useSearch({ from: "/admin/collectors" });
  const navigate = useNavigate();
  const query = useCollectors(props.wallet);
  const collectors = () => query().data ?? [];
  const [editing, setEditing] = createSignal<{ collector?: Collector }>();
  const create = () => setEditing({});
  const opened = () =>
    collectors().find((item) => item.id === search().app) ??
    collectors().find((item) => item.enabled) ??
    collectors()[0];
  return (
    <>
      <QueryState
        query={query()}
        noun="os apps"
        empty={!collectors().length}
        emptyState={
          <EmptyState
            glow={false}
            icon={<Plug class="size-6 text-ink" />}
            title="Nenhum app próprio nesta carteira"
            description="Sem ele, os vendedores conectam pelo app do Payssage e a taxa fica em 0. Para receber a sua, cadastre o app que você criou no site do provedor."
            action={
              <Button onClick={create}>
                <Plus class="size-4" />
                Novo app
              </Button>
            }
          />
        }
      >
        <PickList
          items={collectors()}
          noun="apps"
          createAction={{ label: "Novo app", onClick: create }}
          item={(collector) => (
            <CollectorLink
              collector={collector}
              open={collector.id === opened()?.id}
            />
          )}
        >
          <Show when={opened()?.id} keyed>
            {(_id) => (
              <Show when={opened()}>
                {(collector) => (
                  <CollectorPanel
                    collector={collector()}
                    onEdit={() => setEditing({ collector: collector() })}
                  />
                )}
              </Show>
            )}
          </Show>
        </PickList>
      </QueryState>
      <Show when={editing()} keyed>
        {(edit) => (
          <CollectorDialog
            wallet={props.wallet}
            collector={edit.collector}
            close={() => setEditing(undefined)}
            onSaved={({ id }) => {
              setEditing(undefined);
              void navigate({
                to: "/admin/collectors",
                search: { ...workspace(), app: id },
                replace: true,
                resetScroll: false,
              });
            }}
          />
        )}
      </Show>
    </>
  );
}

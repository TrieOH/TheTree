import type {
  Wallet,
  WebhookDelivery,
  WebhookDeliveryStatus,
} from "@trieoh/payssage-api/schemas";
import { type TableColumn } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import { Pager } from "@/features/admin/shell/Pager";
import { QueryState } from "@/features/admin/shell/QueryState";
import { agoText, dateTimeText } from "@/shared/lib/dates";
import { ListCard } from "@/shared/ui/ListCard";
import { SectionHeader } from "@/shared/ui/SectionHeader";
import { shortId } from "@/shared/lib/text";
import { rowCover } from "@/shared/ui/row-cover";
import { ChoiceFilter } from "@/shared/ui/ChoiceFilter";
import { useDeliveries } from "../api";
import { deliveryStatuses } from "../model/webhooks";
import { DeliveryDialog, DeliveryStatus } from "./DeliveryDialog";

export function Deliveries(props: {
  wallet: Wallet;
  endpointId: string;
  status?: WebhookDeliveryStatus;
  onStatus: (status?: WebhookDeliveryStatus) => void;
}) {
  const list = useDeliveries(
    props.wallet,
    props.endpointId,
    () => props.status,
  );
  const [open, setOpen] = createSignal<WebhookDelivery>();
  const columns: TableColumn<WebhookDelivery>[] = [
    {
      id: "event",
      header: "Evento",
      cell: (item) => (
        <button
          type="button"
          class={`font-mono ${rowCover}`}
          title={item.event_id}
          onClick={() => setOpen(item)}
        >
          {shortId(item.event_id)}
        </button>
      ),
    },
    {
      id: "response",
      header: "Resposta",
      class: "tabular-nums",
      cell: (item) =>
        item.response_status ? `HTTP ${item.response_status}` : "—",
    },
    {
      id: "attempts",
      header: "Tentativas",
      class: "tabular-nums",
      cell: (item) => item.attempts,
    },
    {
      id: "date",
      header: "Criada",
      cell: (item) => (
        <time title={dateTimeText(item.created_at)}>
          {agoText(item.created_at)}
        </time>
      ),
    },
    {
      id: "status",
      header: "Status",
      align: "right",
      cell: (item) => <DeliveryStatus status={item.status} />,
    },
  ];
  return (
    <section class="mt-6 scroll-mt-20">
      <SectionHeader
        title="Entregas"
        description="Cada evento enviado para este endpoint, com até 5 tentativas."
      >
        <ChoiceFilter
          class="max-sm:w-full sm:w-44"
          label="Status da entrega"
          all="Todos os status"
          names={deliveryStatuses}
          value={props.status}
          onChange={props.onStatus}
        />
      </SectionHeader>
      <QueryState
        query={list.query()}
        noun="as entregas"
        empty={!list.items().length}
        emptyState={
          <p class="rounded-xl border border-dashed border-border py-8 text-center text-sm text-muted-foreground">
            {props.status
              ? "Nenhuma entrega com esse status."
              : "Nada foi enviado ainda. Use Testar para mandar um evento de exemplo."}
          </p>
        }
      >
        <ListCard
          items={list.items()}
          columns={columns}
          narrow
          caption="Entregas do endpoint"
          dimmed={list.turning()}
        />
      </QueryState>
      <Pager pages={list} label="Páginas de entregas" />
      <Show when={open()} keyed>
        {(delivery) => (
          <DeliveryDialog
            wallet={props.wallet}
            delivery={delivery}
            close={() => setOpen(undefined)}
          />
        )}
      </Show>
    </section>
  );
}

import type { Wallet, WebhookEvent } from "@trieoh/payssage-api/schemas";
import {
  Combobox,
  Dialog,
  EmptyState,
  type TableColumn,
} from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import Zap from "~icons/lucide/zap";
import { Pager } from "@/features/admin/shell/Pager";
import { QueryState } from "@/features/admin/shell/QueryState";
import { dateTimeText } from "@/shared/lib/dates";
import { eventName, eventNames } from "@/shared/lib/event-names";
import { ListCard } from "@/shared/ui/ListCard";
import { shortId } from "@/shared/lib/text";
import { rowCover } from "@/shared/ui/row-cover";
import { useEvents } from "../api";
import { EventPayload, EventPaymentLink } from "./EventDetails";

const options = [
  { value: "", label: "Todos os eventos" },
  ...Object.entries(eventNames).map(([value, label]) => ({
    value,
    label,
    keywords: value,
  })),
];

/** Everything that happened in the wallet, sent to an endpoint or not. */
export function Events(props: {
  wallet: Wallet;
  type?: string;
  onType: (type?: string) => void;
}) {
  const list = useEvents(props.wallet, () => props.type || undefined);
  const [open, setOpen] = createSignal<WebhookEvent>();
  const columns: TableColumn<WebhookEvent>[] = [
    {
      id: "type",
      header: "Evento",
      cell: (item) => (
        <button
          type="button"
          class={`text-left font-medium ${rowCover}`}
          onClick={() => setOpen(item)}
        >
          {eventName(item.event_type)}
        </button>
      ),
    },
    {
      id: "code",
      header: "Tipo",
      cell: (item) => (
        <span class="font-mono text-[13px] text-muted-foreground">
          {item.event_type}
        </span>
      ),
    },
    {
      id: "payment",
      header: "Transação",
      cell: (item) => (
        <span class="font-mono" title={item.intent_id ?? undefined}>
          {item.intent_id ? shortId(item.intent_id) : "—"}
        </span>
      ),
    },
    {
      id: "date",
      header: "Data",
      align: "right",
      class: "tabular-nums",
      cell: (item) => dateTimeText(item.received_at),
    },
  ];
  return (
    <section class="scroll-mt-20">
      <Combobox
        class="mb-4 max-sm:w-full sm:w-64"
        aria-label="Tipo de evento"
        placeholder="Todos os eventos"
        options={options}
        value={props.type ?? ""}
        onChange={(type) => props.onType(type || undefined)}
      />
      <QueryState
        query={list.query()}
        noun="os eventos"
        empty={!list.items().length}
        emptyState={
          <EmptyState
            glow={false}
            icon={<Zap class="size-6 text-ink" />}
            title={
              props.type ? "Nenhum evento desse tipo" : "Nenhum evento ainda"
            }
            description="Cada mudança em um pagamento, devolução, disputa ou vendedor vira um evento."
          />
        }
      >
        <ListCard
          items={list.items()}
          columns={columns}
          caption="Eventos da carteira"
          dimmed={list.turning()}
        />
      </QueryState>
      <Pager pages={list} label="Páginas de eventos" />
      <Show when={open()} keyed>
        {(event) => (
          <Dialog
            open
            class="sm:max-w-160"
            title={eventName(event.event_type)}
            description={dateTimeText(event.received_at)}
            footer={
              event.intent_id ? <EventPaymentLink event={event} /> : undefined
            }
            onOpenChange={(next) => {
              if (!next) setOpen(undefined);
            }}
          >
            <EventPayload event={event} />
          </Dialog>
        )}
      </Show>
    </section>
  );
}

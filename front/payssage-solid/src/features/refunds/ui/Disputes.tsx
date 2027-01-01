import type { Dispute, Wallet } from "@trieoh/payssage-api/schemas";
import type { TableColumn } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import Shield from "~icons/lucide/shield-check";
import { dateText, dateTimeText } from "@/shared/lib/dates";
import { useDisputes, type DisputeFilters } from "../api";
import { DisputeStatus } from "./DisputeStatus";
import { DisputeDetails } from "./MoneyBackDetails";
import { amountColumn, MoneyBackList, OpenRow } from "./MoneyBackList";

export function Disputes(props: {
  wallet: Wallet;
  filters: DisputeFilters;
  /** Something of it is filtered out. */
  filtered: boolean;
}) {
  const list = useDisputes(props.wallet, () => props.filters);
  const [open, setOpen] = createSignal<Dispute>();
  const columns: TableColumn<Dispute>[] = [
    {
      id: "payment",
      header: "Transação",
      cell: (item) => (
        <OpenRow id={item.intent_id} onClick={() => setOpen(item)} />
      ),
    },
    {
      id: "status",
      header: "Status",
      cell: (item) => <DisputeStatus status={item.status} />,
    },
    {
      id: "reason",
      header: "Motivo no provedor",
      class: "max-w-56 truncate",
      title: (item) => item.reason,
      cell: (item) => item.reason || "—",
    },
    {
      id: "date",
      header: "Aberta em",
      class: "tabular-nums",
      cell: (item) => dateTimeText(item.created_at),
    },
    {
      id: "by",
      header: "Responder até",
      class: "tabular-nums",
      cell: (item) =>
        item.status === "opened" && item.respond_by
          ? dateText(item.respond_by)
          : "—",
    },
    amountColumn,
  ];
  return (
    <section>
      <MoneyBackList
        list={list}
        columns={columns}
        noun="disputas"
        icon={<Shield class="size-6 text-ink" />}
        emptyTitle={
          props.filtered
            ? "Nenhuma disputa com esses filtros"
            : "Nenhuma disputa até agora"
        }
        emptyHint="Quando um comprador contestar um pagamento no banco, a disputa aparece aqui."
      />
      <Show when={open()} keyed>
        {(dispute) => (
          <DisputeDetails dispute={dispute} close={() => setOpen(undefined)} />
        )}
      </Show>
    </section>
  );
}

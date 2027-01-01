import type { Intent, Refund, Wallet } from "@trieoh/payssage-api/schemas";
import type { TableColumn } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import Undo from "~icons/lucide/undo-2";
import { dateTimeText } from "@/shared/lib/dates";
import { useRefunds, type RefundFilters } from "../api";
import { requesters } from "../model/refunds";
import { RefundDetails } from "./MoneyBackDetails";
import { amountColumn, MoneyBackList, OpenRow } from "./MoneyBackList";
import { RefundStatus } from "./RefundStatus";

export function Refunds(props: {
  wallet: Wallet;
  filters: RefundFilters;
  /** Something of it is filtered out. */
  filtered: boolean;
  /** Tries again one that failed. */
  onRefund: (payment: Intent) => void;
}) {
  const list = useRefunds(props.wallet, () => props.filters);
  const [open, setOpen] = createSignal<Refund>();
  const columns: TableColumn<Refund>[] = [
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
      title: (item) => item.failure,
      cell: (item) => <RefundStatus status={item.status} />,
    },
    {
      id: "reason",
      header: "Motivo",
      class: "max-w-56 truncate",
      title: (item) => item.reason,
      cell: (item) => item.failure || item.reason || "—",
    },
    {
      id: "by",
      header: "Pedida por",
      cell: (item) => requesters[item.requested_by_kind] ?? requesters.unknown,
    },
    {
      id: "date",
      header: "Data",
      class: "tabular-nums",
      cell: (item) => dateTimeText(item.created_at),
    },
    amountColumn,
  ];
  return (
    <section>
      <MoneyBackList
        list={list}
        columns={columns}
        noun="devoluções"
        icon={<Undo class="size-6 text-ink" />}
        emptyTitle={
          props.filtered
            ? "Nenhuma devolução com esses filtros"
            : "Nenhuma devolução até agora"
        }
        emptyHint="Para devolver um pagamento, use Nova devolução ou abra ele em Transações."
      />
      <Show when={open()} keyed>
        {(refund) => (
          <RefundDetails
            refund={refund}
            close={() => setOpen(undefined)}
            onRetry={(payment) => {
              setOpen(undefined);
              props.onRefund(payment);
            }}
          />
        )}
      </Show>
    </section>
  );
}

import { Button, EmptyState } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import Receipt from "~icons/lucide/receipt-text";

export function TransactionsEmpty(props: {
  sandbox: boolean;
  /** Every wallet was looked at, and not just one. */
  every?: boolean;
  /** Set while the period or a filter may be hiding some. */
  onShowAll?: () => void;
  /** Only the last days were looked at. */
  recent?: boolean;
}) {
  return (
    <EmptyState
      glow={false}
      icon={<Receipt class="size-6 text-ink" />}
      title={
        props.onShowAll
          ? "Nenhuma transação com esses filtros"
          : props.recent
            ? "Nenhuma transação nos últimos 30 dias"
            : "Ainda não há transações"
      }
      description={
        props.onShowAll
          ? "Pode haver pagamentos em outro período."
          : props.sandbox
            ? `Os pagamentos de teste ${props.every ? "das carteiras" : "desta carteira"} aparecerão aqui.`
            : `Os pagamentos ${props.every ? "das carteiras" : "desta carteira"} aparecerão aqui assim que forem criados.`
      }
      action={
        <Show when={props.onShowAll}>
          <Button variant="outline" onClick={() => props.onShowAll?.()}>
            Ver todo o período
          </Button>
        </Show>
      }
    />
  );
}

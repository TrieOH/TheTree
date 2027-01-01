import type { Intent } from "@trieoh/payssage-api/schemas";
import { ChartPanel, cn } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import { isApproved } from "../../model/report";
import { money } from "../../model/transactions";

function Line(props: { label: string; value: string; strong?: boolean }) {
  return (
    <div
      class={cn(
        "flex items-baseline justify-between gap-4 py-2 text-sm",
        props.strong && "border-t border-border pt-3 font-semibold",
      )}
    >
      <dt class={props.strong ? undefined : "text-muted-foreground"}>
        {props.label}
      </dt>
      <dd class="tabular-nums">{props.value}</dd>
    </div>
  );
}

/** Where the money of one payment is. The provider's own fee isn't known here. */
export function AmountCard(props: { payment: Intent }) {
  const amount = (cents: number) => money(cents, props.payment.currency);
  const fee = () => props.payment.fee_received_cents ?? props.payment.fee_cents;
  const back = () => props.payment.refunded_cents;
  return (
    <ChartPanel title="Valores">
      <dl class="-my-2">
        <Line
          label={props.payment.donation ? "Doação" : "Cobrado"}
          value={amount(props.payment.amount_cents)}
        />
        <Show when={fee() > 0}>
          <Line
            label={
              props.payment.fee_bps
                ? `Sua taxa (${(props.payment.fee_bps / 100).toLocaleString("pt-BR")}%)`
                : "Sua taxa"
            }
            value={amount(fee())}
          />
        </Show>
        <Show when={back() > 0}>
          <Line label="Devolvido ao comprador" value={"− " + amount(back())} />
        </Show>
        <Show when={props.payment.fee_refunded_cents > 0}>
          <Line
            label="Taxa devolvida"
            value={amount(props.payment.fee_refunded_cents)}
          />
        </Show>
        <Show when={isApproved(props.payment.status)}>
          <Line
            strong
            label="Restante"
            value={amount(props.payment.amount_cents - back())}
          />
        </Show>
      </dl>
    </ChartPanel>
  );
}

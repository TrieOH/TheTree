import type { Dispute, Intent, Refund } from "@trieoh/payssage-api/schemas";
import { ChartPanel } from "@trieoh/ui-solid";
import { createSignal, For, Show } from "solid-js";
import { DisputeStatus } from "@/features/refunds/ui/DisputeStatus";
import {
  DisputeDetails,
  RefundDetails,
} from "@/features/refunds/ui/MoneyBackDetails";
import { RefundStatus } from "@/features/refunds/ui/RefundStatus";
import { dateText, dateTimeText } from "@/shared/lib/dates";
import { money } from "../../model/transactions";

/** Opens the details, from anywhere in the item. */
const Open = (props: { label: string; onClick: () => void }) => (
  <button
    type="button"
    aria-label={props.label}
    class="absolute inset-0 cursor-pointer rounded-md outline-none hover:bg-foreground/3 focus-visible:outline-2 focus-visible:outline-ring"
    onClick={() => props.onClick()}
  />
);

/** The refunds and disputes of one payment. Nothing when it has none. */
export function PaymentMoneyBack(props: {
  refunds: Refund[];
  disputes: Dispute[];
  currency: string;
  onRefund: (payment: Intent) => void;
}) {
  const [refund, setRefund] = createSignal<Refund>();
  const [dispute, setDispute] = createSignal<Dispute>();
  return (
    <>
      <Show when={props.refunds.length}>
        <ChartPanel title="Devoluções">
          <ul class="-my-2 divide-y divide-border text-sm">
            <For each={props.refunds}>
              {(refund) => (
                <li class="relative -mx-2 space-y-1 px-2 py-2.5">
                  <Open
                    label={`Detalhes da devolução de ${dateTimeText(refund.created_at)}`}
                    onClick={() => setRefund(refund)}
                  />
                  <div class="flex items-center justify-between gap-3">
                    <RefundStatus status={refund.status} />
                    <span class="font-semibold tabular-nums">
                      {money(refund.amount_cents, props.currency)}
                    </span>
                  </div>
                  <p class="text-xs text-muted-foreground">
                    {dateTimeText(refund.created_at)}
                    {refund.reason ? ` · ${refund.reason}` : ""}
                  </p>
                  <Show when={refund.failure}>
                    <p class="text-xs text-destructive dark:text-destructive-foreground">
                      {refund.failure}
                    </p>
                  </Show>
                </li>
              )}
            </For>
          </ul>
        </ChartPanel>
      </Show>
      <Show when={props.disputes.length}>
        <ChartPanel
          title="Disputas"
          note="Quem responde é o vendedor, no site do provedor"
        >
          <ul class="-my-2 divide-y divide-border text-sm">
            <For each={props.disputes}>
              {(dispute) => (
                <li class="relative -mx-2 space-y-1 px-2 py-2.5">
                  <Open
                    label={`Detalhes da disputa de ${dateTimeText(dispute.created_at)}`}
                    onClick={() => setDispute(dispute)}
                  />
                  <div class="flex items-center justify-between gap-3">
                    <DisputeStatus status={dispute.status} />
                    <span class="font-semibold tabular-nums">
                      {money(dispute.amount_cents, props.currency)}
                    </span>
                  </div>
                  <p class="text-xs text-muted-foreground">
                    {dateTimeText(dispute.created_at)}
                    {dispute.reason ? ` · ${dispute.reason}` : ""}
                  </p>
                  <Show
                    when={dispute.status === "opened" && dispute.respond_by}
                  >
                    {(by) => (
                      <p class="text-xs font-medium">
                        Responder até {dateText(by())}
                      </p>
                    )}
                  </Show>
                </li>
              )}
            </For>
          </ul>
        </ChartPanel>
      </Show>
      <Show when={refund()} keyed>
        {(opened) => (
          <RefundDetails
            here
            refund={opened}
            close={() => setRefund(undefined)}
            onRetry={(payment) => {
              setRefund(undefined);
              props.onRefund(payment);
            }}
          />
        )}
      </Show>
      <Show when={dispute()} keyed>
        {(opened) => (
          <DisputeDetails
            here
            dispute={opened}
            close={() => setDispute(undefined)}
          />
        )}
      </Show>
    </>
  );
}

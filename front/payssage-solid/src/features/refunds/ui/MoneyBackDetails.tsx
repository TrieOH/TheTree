import type { JSX } from "@solidjs/web";
import { Link } from "@tanstack/solid-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useQuery } from "@trieoh/front-core-solid";
import type { Dispute, Intent, Refund } from "@trieoh/payssage-api/schemas";
import { Button, buttonVariants, Callout, Dialog } from "@trieoh/ui-solid";
import { For, Show, untrack, type ParentProps } from "solid-js";
import ArrowRight from "~icons/lucide/arrow-right";
import RotateCw from "~icons/lucide/rotate-cw";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { paymentQuery } from "@/features/transactions/api";
import { refundable } from "@/features/transactions/model/refund";
import { money } from "@/features/transactions/model/transactions";
import { dateText, dateTimeText } from "@/shared/lib/dates";
import { providerName } from "@/shared/lib/providers";
import { Fact } from "@/shared/ui/Fact";
import { shortId } from "@/shared/lib/text";
import { plainAmount, requesters } from "../model/refunds";
import { DisputeStatus } from "./DisputeStatus";
import { RefundStatus } from "./RefundStatus";

/** The payment says the currency, the order and the provider, which these don't. */
function usePayment(id: string) {
  const { auth } = useAuth();
  const query = useQuery(() => paymentQuery(auth.profile()?.id, id));
  const payment = () => query().data;
  const amount = (cents: number) => {
    const found = payment();
    return found ? money(cents, found.currency) : plainAmount(cents);
  };
  return { payment, amount };
}

function Details(
  props: ParentProps<{
    title: string;
    amount: string;
    status: JSX.Element;
    payment?: Intent;
    /** The dialog is over the page of the payment itself. */
    here?: boolean;
    action?: JSX.Element;
    close: () => void;
  }>,
) {
  const { search } = useConsoleWorkspace();
  return (
    <Dialog
      open
      class="sm:max-w-120"
      title={props.title}
      onOpenChange={(open) => {
        if (!open) props.close();
      }}
      footer={
        <Show when={props.action || (!props.here && props.payment)}>
          <Show when={!props.here && props.payment}>
            {(payment) => (
              <Link
                to="/admin/transactions/$intentId"
                params={{ intentId: payment().id }}
                search={{ org: search().org, wallet: payment().wallet_id }}
                class={buttonVariants({ variant: "outline" })}
              >
                Abrir transação
                <ArrowRight class="size-4" />
              </Link>
            )}
          </Show>
          {props.action}
        </Show>
      }
    >
      <div class="grid gap-4 text-sm">
        <div class="flex items-center justify-between gap-3">
          <span class="font-heading text-2xl font-semibold tracking-tight tabular-nums">
            {props.amount}
          </span>
          {props.status}
        </div>
        {props.children}
      </div>
    </Dialog>
  );
}
const PaymentRows = (props: { payment?: Intent; id: string }) => (
  <>
    <Fact label="Transação" copy={props.id}>
      <span class="font-mono text-[13px]" title={props.id}>
        {shortId(props.id)}
      </span>
    </Fact>
    <Show when={props.payment?.external_id}>
      {(order) => (
        <Fact label="Pedido" copy={order()}>
          <span class="font-mono text-[13px]" title={order()}>
            {order()}
          </span>
        </Fact>
      )}
    </Show>
  </>
);
const facts = "divide-y divide-border border-y border-border";

export function RefundDetails(props: {
  refund: Refund;
  here?: boolean;
  /** Asks for the refund again, when it failed and there is still money to return. */
  onRetry?: (payment: Intent) => void;
  close: () => void;
}) {
  const { may } = useConsoleWorkspace();
  const { payment, amount } = usePayment(untrack(() => props.refund.intent_id));
  const nameOf = (id: string) =>
    payment()?.items?.find((item) => item.id === id)?.name ?? id;
  const retry = () => {
    const found = payment();
    return props.onRetry &&
      props.refund.status === "failed" &&
      may("finance") &&
      found &&
      refundable(found) > 0
      ? found
      : undefined;
  };
  return (
    <Details
      title="Devolução"
      amount={amount(props.refund.amount_cents)}
      status={<RefundStatus status={props.refund.status} />}
      payment={payment()}
      here={props.here}
      close={props.close}
      action={
        <Show when={retry()}>
          {(found) => (
            <Button onClick={() => props.onRetry?.(found())}>
              <RotateCw class="size-4" />
              Tentar de novo
            </Button>
          )}
        </Show>
      }
    >
      <Show when={props.refund.failure}>
        {(failure) => (
          <Callout tone="destructive" title="Por que falhou">
            {failure()}
          </Callout>
        )}
      </Show>
      <dl class={facts}>
        <PaymentRows payment={payment()} id={props.refund.intent_id} />
        <Show when={props.refund.reason}>
          {(reason) => (
            <Fact label="Motivo">
              <span title={reason()}>{reason()}</span>
            </Fact>
          )}
        </Show>
        <Fact label="Pedida por">
          {requesters[props.refund.requested_by_kind] ?? requesters.unknown}
        </Fact>
        <Fact label="Pedida em">{dateTimeText(props.refund.created_at)}</Fact>
        <Show when={props.refund.fee_cents}>
          {(fee) => (
            <Fact label="Devolvido da sua taxa">
              <span class="tabular-nums">{amount(fee())}</span>
            </Fact>
          )}
        </Show>
        <Show when={props.refund.provider_refund_id}>
          {(id) => (
            <Fact label="ID no provedor" copy={id()}>
              <span class="font-mono text-[13px]" title={id()}>
                {id()}
              </span>
            </Fact>
          )}
        </Show>
      </dl>
      <Show when={props.refund.items.length}>
        <div>
          <h3 class="mb-1.5 font-medium">Itens devolvidos</h3>
          <ul class="space-y-1 text-muted-foreground">
            <For each={props.refund.items}>
              {(item) => (
                <li class="flex justify-between gap-3">
                  <span class="min-w-0 truncate">{nameOf(item.item_id)}</span>
                  <span class="tabular-nums">{item.quantity}×</span>
                </li>
              )}
            </For>
          </ul>
        </div>
      </Show>
    </Details>
  );
}

export function DisputeDetails(props: {
  dispute: Dispute;
  here?: boolean;
  close: () => void;
}) {
  const { payment, amount } = usePayment(
    untrack(() => props.dispute.intent_id),
  );
  const provider = () => {
    const found = payment();
    return found ? `do ${providerName(found.provider)}` : "do provedor";
  };
  return (
    <Details
      title="Disputa"
      amount={amount(props.dispute.amount_cents)}
      status={<DisputeStatus status={props.dispute.status} />}
      payment={payment()}
      here={props.here}
      close={props.close}
    >
      <Show when={props.dispute.status === "opened"}>
        <Callout
          tone="warning"
          title={
            props.dispute.respond_by
              ? `Responda até ${dateText(props.dispute.respond_by)}`
              : "Falta responder"
          }
        >
          Quem responde é o vendedor, no site {provider()}. Procure pelo ID da
          disputa e envie os comprovantes da venda.
        </Callout>
      </Show>
      <dl class={facts}>
        <Fact label="ID da disputa" copy={props.dispute.provider_dispute_id}>
          <span
            class="font-mono text-[13px]"
            title={props.dispute.provider_dispute_id}
          >
            {props.dispute.provider_dispute_id}
          </span>
        </Fact>
        <PaymentRows payment={payment()} id={props.dispute.intent_id} />
        <Show when={payment()?.seller_id}>
          {(seller) => (
            <Fact label="Vendedor" copy={seller()}>
              <span class="font-mono text-[13px]" title={seller()}>
                {shortId(seller())}
              </span>
            </Fact>
          )}
        </Show>
        <Show when={props.dispute.reason}>
          {(reason) => (
            <Fact label="Motivo no provedor">
              <span title={reason()}>{reason()}</span>
            </Fact>
          )}
        </Show>
        <Fact label="Aberta em">{dateTimeText(props.dispute.created_at)}</Fact>
        <Show when={props.dispute.status !== "opened"}>
          <Fact label="Decidida em">
            {dateTimeText(props.dispute.updated_at)}
          </Fact>
        </Show>
      </dl>
    </Details>
  );
}

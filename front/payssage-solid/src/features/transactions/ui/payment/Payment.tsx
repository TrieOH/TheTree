import { Link, useSearch } from "@tanstack/solid-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useQuery } from "@trieoh/front-core-solid";
import type { Intent } from "@trieoh/payssage-api/schemas";
import {
  Button,
  buttonVariants,
  Callout,
  ChartPanel,
  CodeBlock,
  EmptyState,
  Skeleton,
} from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import ArrowLeft from "~icons/lucide/arrow-left";
import FlaskConical from "~icons/lucide/flask-conical";
import Undo from "~icons/lucide/undo-2";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { pageWidth } from "@/features/admin/shell/AdminPage";
import { PageBand } from "@/features/admin/shell/PageBand";
import { QueryState } from "@/features/admin/shell/QueryState";
import { testMode } from "@/features/testmode/model/enabled";
import { SimulateRefund } from "@/features/testmode/ui/SimulateRefund";
import { Environment } from "@/features/wallets/ui/Environment";
import { httpStatus } from "@/shared/lib/api-response";
import { dateTimeText } from "@/shared/lib/dates";
import { paymentQuery } from "../../api";
import { usePaymentDetails } from "../../api/usePaymentDetails";
import { refundable } from "../../model/refund";
import { isOpen } from "../../model/report";
import { methods, money } from "../../model/transactions";
import { PaymentStatus } from "../TransactionTable";
import { AmountCard } from "./AmountCard";
import { CancelPayment } from "./CancelPayment";
import { PaymentFacts } from "./PaymentFacts";
import { PaymentItems } from "./PaymentItems";
import { PaymentMoneyBack } from "./PaymentMoneyBack";
import { PaymentNotes } from "./PaymentNotes";
import { PaymentTimeline } from "./PaymentTimeline";
import { RefundDialog } from "./RefundDialog";

/** Back to the list, and what can be done to the payment as it is now. */
function Toolbar(props: { payment: Intent; onRefund: () => void }) {
  const { may, search } = useConsoleWorkspace();
  const from = useSearch({ from: "/admin/transactions_/$intentId" });
  const open = () => isOpen(props.payment.status);
  return (
    <div class="mb-4 flex flex-wrap items-center gap-2">
      <Link
        to="/admin/transactions"
        search={{
          ...search(),
          wallet: props.payment.wallet_id,
          view: from().view,
        }}
        class={buttonVariants({ variant: "ghost" }) + " mr-auto -ml-2.5"}
      >
        <ArrowLeft class="size-4" />
        Transações
      </Link>
      <Show when={open() && props.payment.sandbox_url}>
        {(url) => (
          <a
            href={url()}
            target="_blank"
            rel="noreferrer"
            class={buttonVariants({ variant: "outline" })}
          >
            <FlaskConical class="size-4" />
            Simular pagamento
          </a>
        )}
      </Show>
      <Show when={open() && may("admin")}>
        <CancelPayment payment={props.payment} />
      </Show>
      <Show
        when={testMode && props.payment.status === "succeeded" && may("admin")}
      >
        <SimulateRefund intentId={props.payment.id} />
      </Show>
      <Show when={refundable(props.payment) > 0 && may("finance")}>
        <Button variant="outline" onClick={() => props.onRefund()}>
          <Undo class="size-4" />
          Devolver
        </Button>
      </Show>
    </div>
  );
}

function Details(props: { payment: Intent }) {
  const payment = () => props.payment;
  const { refunds, disputes, timeline } = usePaymentDetails(payment);
  const [refunding, setRefunding] = createSignal(false);
  return (
    <>
      <PageBand
        title={money(props.payment.amount_cents, props.payment.currency)}
        id={props.payment.id}
        copyLabel="Copiar ID da transação"
        badge={
          <Show when={props.payment.sandbox}>
            <Environment sandbox />
          </Show>
        }
        art={{ id: props.payment.wallet_id, sandbox: props.payment.sandbox }}
      >
        <span class="font-medium text-foreground">
          <PaymentStatus status={props.payment.status} />
        </span>
        <Show when={props.payment.method}>
          {(method) => <span>{methods[method()]}</span>}
        </Show>
        <time datetime={props.payment.created_at}>
          {dateTimeText(props.payment.created_at)}
        </time>
      </PageBand>
      <div class={pageWidth + " py-5 sm:py-6"}>
        <Toolbar payment={props.payment} onRefund={() => setRefunding(true)} />
        <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_22rem]">
          <div class="grid gap-4">
            <PaymentNotes payment={props.payment} />
            <Show
              when={
                props.payment.items?.length ? props.payment.items : undefined
              }
            >
              {(items) => (
                <PaymentItems
                  items={items()}
                  currency={props.payment.currency}
                />
              )}
            </Show>
            <ChartPanel title="Linha do tempo">
              <QueryState
                query={timeline()}
                noun="a linha do tempo"
                skeleton={<Skeleton class="h-40 w-full rounded-lg" />}
              >
                <PaymentTimeline
                  entries={timeline().data ?? []}
                  currency={props.payment.currency}
                />
              </QueryState>
            </ChartPanel>
            <Show when={props.payment.metadata}>
              {(metadata) => (
                <CodeBlock
                  filename="metadata.json"
                  format={false}
                  showLineNumbers={false}
                  code={JSON.stringify(metadata(), null, 2)}
                />
              )}
            </Show>
          </div>
          <div class="grid gap-4">
            <AmountCard payment={props.payment} />
            <PaymentMoneyBack
              refunds={refunds().data ?? []}
              disputes={disputes().data ?? []}
              currency={props.payment.currency}
              onRefund={() => setRefunding(true)}
            />
            <Show when={refunds().isError || disputes().isError}>
              <Callout tone="warning">
                Não foi possível carregar as devoluções e disputas. Recarregue a
                página.
              </Callout>
            </Show>
            <PaymentFacts payment={props.payment} />
          </div>
        </div>
      </div>
      <Show when={refunding()}>
        <RefundDialog
          payment={props.payment}
          close={() => setRefunding(false)}
        />
      </Show>
    </>
  );
}

export function Payment(props: { id: string }) {
  const { auth } = useAuth();
  const { search } = useConsoleWorkspace();
  const query = useQuery(() => paymentQuery(auth.profile()?.id, props.id));
  const missing = () => [404, 422].includes(httpStatus(query().error) ?? 0);
  return (
    <Show
      when={query().data}
      fallback={
        <div class={pageWidth + " py-6 sm:py-8"}>
          <Show
            when={!missing()}
            fallback={
              <EmptyState
                glow={false}
                title="Transação não encontrada"
                description="Ela pode ser de uma carteira que você não acessa."
                action={
                  <Link
                    to="/admin/transactions"
                    search={search()}
                    class={buttonVariants({ variant: "outline" })}
                  >
                    Ver transações
                  </Link>
                }
              />
            }
          >
            <QueryState query={query()} noun="a transação" />
          </Show>
        </div>
      }
    >
      {(payment) => <Details payment={payment()} />}
    </Show>
  );
}

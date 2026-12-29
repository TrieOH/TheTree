import { Link } from "@tanstack/solid-router";
import type {
  Intent,
  IntentStatus,
  Wallet,
} from "@trieoh/payssage-api/schemas";
import { cn, CopyButton, Table, type TableColumn } from "@trieoh/ui-solid";
import { For, Show } from "solid-js";
import Card from "~icons/lucide/credit-card";
import QrCode from "~icons/lucide/qr-code";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { listTable } from "@/shared/ui/ListCard";
import { rowCover } from "@/shared/ui/row-cover";
import {
  methods,
  money,
  statusDots,
  statuses,
  walletName,
} from "../model/transactions";

const day = new Intl.DateTimeFormat("pt-BR", { dateStyle: "short" });
const time = new Intl.DateTimeFormat("pt-BR", { timeStyle: "short" });

const unpaid: IntentStatus[] = ["cancelled", "rejected", "failed"];

/** The link covers the row it is in, which has to be `relative`. */
function Order(props: { item: Intent; every?: boolean }) {
  const { search } = useConsoleWorkspace();
  const label = () => props.item.external_id || props.item.id;
  return (
    <div class="flex min-w-0 items-center gap-1">
      <Link
        to="/admin/transactions/$intentId"
        // Pointing at the rows on the way to one would ask for all of them.
        preload={false}
        params={{ intentId: props.item.id }}
        search={{
          org: search().org,
          wallet: props.item.wallet_id,
          // The way back is to where all of them are.
          view: props.every ? "all" : undefined,
        }}
        class={`max-w-40 truncate font-mono ${rowCover}`}
        title={label()}
      >
        {label()}
      </Link>
      <CopyButton
        size="sm"
        class="relative z-1 -my-1"
        label="Copiar ID da transação"
        text={props.item.id}
      />
    </div>
  );
}

export function PaymentStatus(props: { status: IntentStatus }) {
  return (
    <span class="flex items-center gap-2">
      <span
        aria-hidden="true"
        class={cn("size-2 shrink-0 rounded-full", statusDots[props.status])}
      />
      {statuses[props.status]}
    </span>
  );
}

function Method(props: { item: Intent }) {
  return (
    <Show
      when={props.item.method}
      fallback={<span aria-label="Método não informado">—</span>}
    >
      {(method) => (
        <span class="flex items-center gap-2 text-muted-foreground">
          {method() === "pix" ? (
            <QrCode class="size-4" aria-hidden="true" />
          ) : (
            <Card class="size-4" aria-hidden="true" />
          )}
          {methods[method()]}
        </span>
      )}
    </Show>
  );
}

function Created(props: { item: Intent }) {
  const at = () => new Date(props.item.created_at);
  return (
    <time datetime={props.item.created_at} class="tabular-nums">
      {day.format(at())}{" "}
      <span class="text-muted-foreground">{time.format(at())}</span>
    </time>
  );
}

function Amount(props: { item: Intent }) {
  return (
    <div class="text-right whitespace-nowrap tabular-nums">
      <span
        class={
          unpaid.includes(props.item.status)
            ? "text-muted-foreground"
            : "font-semibold"
        }
      >
        {money(props.item.amount_cents, props.item.currency)}
      </span>
      <Show when={props.item.refunded_cents > 0}>
        <div class="text-xs text-muted-foreground">
          {props.item.refunded_cents >= props.item.amount_cents
            ? "Devolução total"
            : "Devolvido: " +
              money(props.item.refunded_cents, props.item.currency)}
        </div>
      </Show>
    </div>
  );
}

type Wallets = readonly Wallet[];

const WalletOf = (props: { item: Intent; wallets?: Wallets }) => {
  const name = () => walletName(props.wallets, props.item.wallet_id);
  return (
    <span class="block max-w-40 truncate" title={name()}>
      {name()}
    </span>
  );
};

const columns = (wallets?: Wallets): TableColumn<Intent>[] => [
  {
    id: "order",
    header: "Pedido",
    cell: (item) => <Order item={item} every={Boolean(wallets)} />,
  },
  ...(wallets
    ? [
        {
          id: "wallet",
          header: "Carteira",
          cell: (item: Intent) => <WalletOf item={item} wallets={wallets} />,
        },
      ]
    : []),
  {
    id: "status",
    header: "Status",
    cell: (item) => <PaymentStatus status={item.status} />,
  },
  { id: "method", header: "Método", cell: (item) => <Method item={item} /> },
  { id: "date", header: "Criação", cell: (item) => <Created item={item} /> },
  {
    id: "amount",
    header: "Valor",
    align: "right",
    cell: (item) => <Amount item={item} />,
  },
];
export function TransactionTable(props: {
  items: Intent[];
  /** Set when they are of more than one, to say which. */
  wallets?: Wallets;
}) {
  return (
    <div class="@container overflow-hidden rounded-xl border border-border bg-card">
      <Table
        columns={columns(props.wallets)}
        items={props.items}
        caption="Transações"
        class={cn(listTable, "hidden @2xl:block")}
      />
      <ul
        aria-label="Transações"
        class="divide-y divide-border text-sm @2xl:hidden"
      >
        <For each={props.items}>
          {(item) => (
            <li class="relative space-y-1.5 px-4 py-3">
              <div class="flex items-center justify-between gap-2">
                <Order item={item} every={Boolean(props.wallets)} />
                <Amount item={item} />
              </div>
              <div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs">
                <PaymentStatus status={item.status} />
                <Method item={item} />
                <Show when={props.wallets}>
                  <WalletOf item={item} wallets={props.wallets} />
                </Show>
                <span class="ml-auto">
                  <Created item={item} />
                </span>
              </div>
            </li>
          )}
        </For>
      </ul>
    </div>
  );
}

import type { JSX } from "@solidjs/web";
import { For, Show, createMemo, createSignal, createUniqueId, onCleanup } from "solid-js";
import type { EditionPurchase } from "@trieoh/univents-api/schemas";

import CalendarClockIcon from "~icons/lucide/calendar-clock";
import CheckIcon from "~icons/lucide/check";
import ChevronDownIcon from "~icons/lucide/chevron-down";
import CopyIcon from "~icons/lucide/copy";
import PackageIcon from "~icons/lucide/package";
import TicketIcon from "~icons/lucide/ticket";
import Undo2 from "~icons/lucide/undo-2";
import UsersIcon from "~icons/lucide/users";

import { Button, cn } from "@trieoh/ui-solid";
import { Reveal } from "@/shared/ui/Reveal";

const CalendarClock = CalendarClockIcon as unknown as (props: { class?: string }) => JSX.Element;
const Check = CheckIcon as unknown as (props: { class?: string }) => JSX.Element;
const ChevronDown = ChevronDownIcon as unknown as (props: { class?: string }) => JSX.Element;
const Copy = CopyIcon as unknown as (props: { class?: string }) => JSX.Element;
const Package = PackageIcon as unknown as (props: { class?: string }) => JSX.Element;
const Ticket = TicketIcon as unknown as (props: { class?: string }) => JSX.Element;
const Users = UsersIcon as unknown as (props: { class?: string }) => JSX.Element;

interface StatusStyle {
  label?: string;
  dot: string;
}

interface ItemMeta {
  icon: (props: { class?: string }) => JSX.Element;
  label: string;
}

const STATUS_STYLES: Record<string, StatusStyle> = {
  paid: {
    label: "Pago",
    dot: "bg-emerald-400",
  },
  completed: {
    label: "Concluído",
    dot: "bg-emerald-400",
  },
  confirmed: {
    label: "Confirmado",
    dot: "bg-emerald-400",
  },
  approved: {
    label: "Aprovado",
    dot: "bg-emerald-400",
  },
  expired: {
    label: "Expirado",
    dot: "bg-slate-400",
  },
  rejected: {
    label: "Rejeitado",
    dot: "bg-rose-400",
  },
  pending: {
    label: "Pendente",
    dot: "bg-amber-400",
  },
  processing: {
    label: "Processando",
    dot: "bg-amber-400",
  },
  failed: {
    label: "Falhou",
    dot: "bg-rose-400",
  },
  cancelled: {
    label: "Cancelado",
    dot: "bg-rose-400",
  },
  refunded: {
    label: "Reembolsado",
    dot: "bg-slate-400",
  },
};

const DEFAULT_STATUS: StatusStyle = {
  dot: "bg-slate-400",
};

const REFUNDABLE_STATUSES = ["paid", "completed", "confirmed", "approved"];

const STATUS_MESSAGES: Record<string, string> = {
  approved: "Pagamento aprovado.",
  cancelled: "Compra cancelada.",
  completed: "Compra concluída.",
  confirmed: "Compra confirmada.",
  expired: "O prazo desta compra expirou.",
  failed: "Não foi possível concluir o pagamento.",
  paid: "Pagamento confirmado.",
  pending: "Aguardando confirmação do pagamento.",
  processing: "Pagamento em processamento.",
  refunded: "Compra reembolsada.",
  rejected: "Pagamento rejeitado.",
};

const ITEM_META: Record<string, ItemMeta> = {
  ticket: { icon: Ticket, label: "Ingresso" },
  product: { icon: Package, label: "Produto" },
  program_occurrence: { icon: CalendarClock, label: "Sessão" },
};

function humanizeStatus(status: string): string {
  return status
    .replaceAll("_", " ")
    .replace(/\b\w/g, (character) => character.toUpperCase());
}

function statusStyle(status: string): Required<StatusStyle> {
  const key = status.toLowerCase();
  const style = STATUS_STYLES[key] ?? DEFAULT_STATUS;
  return {
    dot: style.dot,
    label: style.label ?? humanizeStatus(status),
  };
}

function formatMoney(cents: number, currency?: string | null): string {
  try {
    return new Intl.NumberFormat("pt-BR", {
      style: "currency",
      currency: currency || "BRL",
    }).format((cents || 0) / 100);
  } catch {
    return `${((cents || 0) / 100).toFixed(2)} ${currency || ""}`;
  }
}

function formatDate(iso: string | null | undefined): string {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "—";
  return d.toLocaleDateString("pt-BR", {
    day: "2-digit",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

function shortId(id: string | null | undefined): string {
  if (!id) return "—";
  return id.length > 10 ? `…${id.slice(-8)}` : id;
}

function shortItemId(id: string | null | undefined): string {
  if (!id) return "";
  return id.length > 8 ? id.slice(-8) : id;
}

export interface AdminPurchaseCardProps {
  purchase: EditionPurchase;
  index?: number;
  animate?: boolean;
  onRefund?: (purchase: EditionPurchase) => void;
}

export function AdminPurchaseCard(props: AdminPurchaseCardProps): JSX.Element {
  const detailsId = createUniqueId();
  let copyTimer: ReturnType<typeof setTimeout> | undefined;
  onCleanup(() => clearTimeout(copyTimer));

  const [open, setOpen] = createSignal(false);
  const [copied, setCopied] = createSignal(false);

  const s = () => statusStyle(props.purchase.status);
  const attendees = () => props.purchase.attendees || [];
  const items = () => props.purchase.items || [];
  const itemCount = createMemo(() => items().reduce((count, item) => count + item.quantity, 0));
  const methodName = () => {
    const method = props.purchase.payment_method;
    if (method === "pix") return "Pix";
    if (method === "credit_card") return "Cartão de crédito";
    return method ? humanizeStatus(method) : "Sem forma de pagamento";
  };
  const isRefundable = () =>
    REFUNDABLE_STATUSES.includes(String(props.purchase.status || "").toLowerCase());

  const copyId = async (e: MouseEvent) => {
    e.stopPropagation();
    try {
      await navigator.clipboard.writeText(props.purchase.purchase_id);
      setCopied(true);
      clearTimeout(copyTimer);
      copyTimer = setTimeout(() => setCopied(false), 2000);
    } catch {
      // Ignored
    }
  };

  return (
    <Reveal delay={(props.index ?? 0) * 0.05} animate={props.animate} class="min-w-0">
      <article class="min-w-0 rounded-md border border-border/70 bg-card/35 text-card-foreground">
        <button
          type="button"
          aria-expanded={open() ? "true" : "false"}
          aria-controls={detailsId}
          onClick={() => setOpen((value) => !value)}
          class="grid w-full min-w-0 grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-x-3 gap-y-2 rounded-md px-3 py-2.5 text-left transition-colors hover:bg-muted/45 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring lg:grid-cols-[minmax(0,1fr)_minmax(7rem,10rem)_7.5rem_minmax(6rem,auto)_auto] lg:gap-x-5 lg:px-4"
        >
          <span class="min-w-0">
            <span class="block wrap-anywhere text-sm font-medium">
              {props.purchase.payer_email || "Sem e-mail informado"}
            </span>
            <span class="mt-0.5 block text-xs text-muted-foreground">{formatDate(props.purchase.created_at)}</span>
          </span>

          <span class="col-span-2 col-start-1 row-start-2 flex flex-wrap items-center gap-x-3 gap-y-1 lg:contents">
            <span class="text-xs text-muted-foreground lg:col-start-2 lg:row-start-1">
              {methodName()} · {itemCount()} {itemCount() === 1 ? "item" : "itens"}
            </span>
            <span class="inline-flex items-center gap-1.5 text-xs text-muted-foreground lg:col-start-3 lg:row-start-1">
              <span class={cn("size-1.5 shrink-0 rounded-full", s().dot)} aria-hidden="true" />
              {s().label}
            </span>
          </span>

          <span class="col-start-2 row-start-1 text-right text-sm font-medium tabular-nums lg:col-start-4">
            {formatMoney(props.purchase.total_cents, props.purchase.currency)}
          </span>

          <span class="col-start-3 row-span-2 row-start-1 lg:col-start-5 lg:row-span-1">
            <span class="sr-only">Detalhes</span>
            <ChevronDown class={cn("size-4 text-muted-foreground motion-safe:transition-transform", open() && "rotate-180")} aria-hidden="true" />
          </span>
        </button>

        <div id={detailsId} hidden={!open()}>
          <Show when={open()}>
            <div class="space-y-3 rounded-b-md border-t border-border/75 bg-muted/25 px-3 py-4 text-xs sm:px-4">
              <p class="wrap-anywhere text-muted-foreground">
                {props.purchase.status_reason ??
                  STATUS_MESSAGES[props.purchase.status.toLowerCase()] ??
                  `Situação: ${humanizeStatus(props.purchase.status)}.`}
              </p>
              <p class="font-medium">Itens do pedido</p>
              <ul class="divide-y divide-border">
                <For each={items()} fallback={<li class="text-muted-foreground">Nenhum item</li>}>
                  {(item) => {
                    const meta = ITEM_META[item.item_type] || { icon: Package, label: item.item_type };
                    const Icon = meta.icon;
                    return (
                      <li class="flex flex-wrap items-start justify-between gap-x-3 gap-y-1 py-2">
                        <span class="inline-flex min-w-0 items-center gap-1.5">
                          <Icon class="size-3.5 shrink-0 text-muted-foreground" />
                          {meta.label}
                          <span class="font-mono text-muted-foreground" title={item.item_id}>
                            #{shortItemId(item.item_id)}
                          </span>
                        </span>
                        <span class="text-muted-foreground tabular-nums">
                          {item.quantity} × {formatMoney(item.unit_price_cents, props.purchase.currency)}
                        </span>
                      </li>
                    );
                  }}
                </For>
              </ul>
              <Show when={attendees().length > 0}>
                <p class="flex items-center gap-1.5 font-medium">
                  <Users class="size-3.5 text-muted-foreground" />
                  Participantes
                </p>
                <ul class="space-y-2">
                  <For each={attendees()}>
                    {(attendee) => (
                      <li class="grid gap-0.5">
                        <span class="wrap-break-word font-medium">{attendee.name}</span>
                        <span class="break-all text-muted-foreground">{attendee.email}</span>
                      </li>
                    )}
                  </For>
                </ul>
              </Show>
              <div class="flex flex-wrap items-center justify-between gap-2 border-t border-border/70 pt-2">
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  onClick={copyId}
                  aria-label={copied() ? "ID copiado" : "Copiar ID da compra"}
                  title={props.purchase.purchase_id}
                  class="gap-1.5 text-xs text-muted-foreground"
                >
                  <Show when={copied()} fallback={<Copy class="size-3.5" />}>
                    <Check class="size-3.5 text-emerald-500" />
                  </Show>
                  <span class="font-mono">{shortId(props.purchase.purchase_id)}</span>
                </Button>
                <Show when={isRefundable() && props.onRefund}>
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    onClick={() => props.onRefund?.(props.purchase)}
                    class="gap-1.5 text-xs text-muted-foreground hover:text-foreground"
                  >
                    <Undo2 class="size-3.5" aria-hidden="true" />
                    Reembolsar
                  </Button>
                </Show>
              </div>
            </div>
          </Show>
        </div>
      </article>
    </Reveal>
  );
}

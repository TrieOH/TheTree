import {
  downloadPurchaseReceipt,
  paymentLabel,
} from "../model/purchase-receipt";
import { Button, buttonVariants } from "@trieoh/ui-solid";
import { checkoutEventQueryOptions } from "../api/checkout-event";
import { reservationSeconds, reservationClock } from "../model/reservation";
import { resolveStorageUrl } from "@/shared/lib/storage-url";
import {
  createEffect,
  createMemo,
  createSignal,
  For,
  Show,
  type Component,
  onSettled,
  onCleanup,
} from "solid-js";
import { Link } from "@tanstack/solid-router";
import type { Purchase } from "@trieoh/univents-api/schemas";
import { useQuery } from "@trieoh/front-core-solid";
import QRCode from "qrcode";

import { formatMoney } from "@/shared/lib/money";
import { purchaseCatalogQueryOptions } from "../api";

import LucideAlertTriangleRaw from "~icons/lucide/alert-triangle";
import LucideCheckCircle2Raw from "~icons/lucide/check-circle-2";
import LucideClock3Raw from "~icons/lucide/clock-3";
import LucideCopyRaw from "~icons/lucide/copy";
import LucideFileTextRaw from "~icons/lucide/file-text";
import LucideQrCodeRaw from "~icons/lucide/qr-code";
import LucideShieldCheckRaw from "~icons/lucide/shield-check";
import LucideShoppingBagRaw from "~icons/lucide/shopping-bag";
import LucideTicketRaw from "~icons/lucide/ticket";
import LucideXCircleRaw from "~icons/lucide/x-circle";

type IconComponent = Component<{
  class?: string;
}>;

const asIcon = (icon: unknown) => icon as IconComponent;

const LucideAlertTriangle = asIcon(LucideAlertTriangleRaw);
const LucideCheckCircle2 = asIcon(LucideCheckCircle2Raw);
const LucideClock3 = asIcon(LucideClock3Raw);
const LucideCopy = asIcon(LucideCopyRaw);
const LucideFileText = asIcon(LucideFileTextRaw);
const LucideQrCode = asIcon(LucideQrCodeRaw);
const LucideShieldCheck = asIcon(LucideShieldCheckRaw);
const LucideShoppingBag = asIcon(LucideShoppingBagRaw);
const LucideTicket = asIcon(LucideTicketRaw);
const LucideXCircle = asIcon(LucideXCircleRaw);

const statusCopy = {
  pending: [
    "Escaneie para pagar",
    "Confirme o pagamento pelo app do seu banco. A liberação é automática.",
    LucideClock3,
  ],
  approved: [
    "Pedido confirmado",
    "Seu pagamento foi aprovado e os itens já estão disponíveis na sua conta.",
    LucideCheckCircle2,
  ],
  expired: [
    "Reserva expirada",
    "O prazo para pagamento acabou e os itens foram liberados para outros compradores.",
    LucideAlertTriangle,
  ],
  cancelled: [
    "Pedido cancelado",
    "Nenhuma cobrança adicional será feita nesse pedido.",
    LucideXCircle,
  ],
  failed: [
    "Algo deu errado",
    "Não conseguimos processar o pagamento agora.",
    LucideXCircle,
  ],
  rejected: [
    "Pagamento recusado",
    "Não conseguimos processar o seu pagamento no momento.",
    LucideXCircle,
  ],
  refunded: [
    "Pedido reembolsado",
    "O pagamento foi devolvido e os itens desta compra foram cancelados.",
    LucideCheckCircle2,
  ],
} as const;

export default function CheckoutPage(props: {
  purchase: Purchase;
  onRefresh?: () => void;
}) {
  const catalogQuery = useQuery(() =>
    purchaseCatalogQueryOptions(props.purchase),
  );
  const eventQuery = useQuery(() =>
    checkoutEventQueryOptions(props.purchase.edition_id),
  );
  const event = () => eventQuery().data;
  const [now, setNow] = createSignal(Date.now(), { name: "CheckoutPage.now" });
  const remaining = () => reservationSeconds(props.purchase.expires_at, now());
  const deadlineReached = () => isPixPending() && remaining() === 0;
  const [copyError, setCopyError] = createSignal<string>();
  let copyTimer: ReturnType<typeof setTimeout> | undefined;
  onCleanup(() => clearTimeout(copyTimer));
  const catalogData = () => catalogQuery().data ?? {};
  const [downloading, setDownloading] = createSignal(false);
  const [receiptError, setReceiptError] = createSignal(false);

  const downloadReceipt = async () => {
    if (downloading()) return;
    setReceiptError(false);
    setDownloading(true);
    try {
      await downloadPurchaseReceipt(props.purchase, catalogData(), event());
    } catch {
      setReceiptError(true);
    } finally {
      setDownloading(false);
    }
  };

  const [copied, setCopied] = createSignal(false);
  const [qrImage, setQrImage] = createSignal<string>();

  const statusData = createMemo(() => statusCopy[props.purchase.status]);

  const statusHeading = () => statusData()[0];
  const statusBody = () => statusData()[1];

  const renderStatusIcon = () => {
    const StatusIcon = statusData()[2];

    return <StatusIcon class="relative z-10 size-9 md:size-7" />;
  };

  const subtotal = createMemo(() =>
    props.purchase.items.reduce(
      (sum, item) => sum + item.unit_price_cents * item.quantity,
      0,
    ),
  );

  const isPending = createMemo(() => props.purchase.status === "pending");

  const isPixPending = createMemo(
    () => isPending() && props.purchase.payment_method === "pix",
  );

  onSettled(() => {
    const timer = setInterval(() => {
      if (isPixPending()) setNow(Date.now());
    }, 1000);
    return () => clearInterval(timer);
  });
  createEffect(
    () => deadlineReached(),
    (reached) => {
      if (reached) props.onRefresh?.();
    },
  );

  const heading = createMemo(() =>
    deadlineReached()
      ? "Prazo do Pix encerrado"
      : isPixPending()
        ? statusHeading()
        : isPending()
          ? "Pagamento em processamento"
          : statusHeading(),
  );

  const body = createMemo(() =>
    props.purchase.status === "approved" && props.purchase.total_cents === 0
      ? "Sua inscrição foi confirmada. Os itens já estão disponíveis na sua conta."
      : deadlineReached()
        ? "Não pague este código. Estamos verificando o status final do pedido. Se você já pagou, acompanhe a confirmação nas suas compras."
        : isPixPending()
          ? statusBody()
          : isPending()
            ? "Aguarde a confirmação do pagamento. Você será atualizado automaticamente."
            : statusBody(),
  );

  const tone = createMemo(() =>
    props.purchase.status === "approved"
      ? "text-emerald-600 bg-emerald-500/15"
      : isPending()
        ? "text-amber-600 bg-amber-500/15"
        : "text-muted-foreground bg-muted",
  );

  createEffect(
    () => {
      if (!isPixPending() || props.purchase.qr_code_base64) {
        return undefined;
      }

      return props.purchase.qr_code ?? undefined;
    },

    (qrCode) => {
      if (!qrCode) {
        setQrImage(undefined);
        return;
      }

      let cancelled = false;

      QRCode.toDataURL(qrCode, {
        margin: 0,
        width: 220,
      })
        .then((image) => {
          if (!cancelled) setQrImage(image);
        })
        .catch(() => {
          if (!cancelled) setQrImage(undefined);
        });

      return () => {
        cancelled = true;
      };
    },
  );

  return (
    <div class="min-h-screen min-w-0 overflow-x-hidden bg-background px-2 pt-4 pb-[calc(5rem+env(safe-area-inset-bottom))] text-foreground sm:px-6 min-[360px]:px-4 md:min-h-0 md:pb-28">
      <div class="relative mx-auto grid min-w-0 w-full max-w-5xl overflow-visible rounded-xl border border-dashed border-border bg-card shadow-xl md:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
        {/* Order Summary                */}
        <section class="flex min-w-0 flex-col overflow-hidden rounded-t-[calc(0.75rem-2px)] bg-muted p-4 sm:p-8 min-[360px]:p-6 md:rounded-l-[calc(0.75rem-2px)] md:rounded-tr-none md:rounded-br-none">
          <p class="text-[11px] font-bold uppercase tracking-widest text-muted-foreground">
            Resumo do pedido
          </p>

          <Show when={event()}>
            {(loaded) => (
              <div class="mt-5 space-y-1">
                <p class="font-semibold">{loaded().name}</p>
                <p class="text-sm text-muted-foreground">
                  Seu pedido para este evento
                </p>
              </div>
            )}
          </Show>
          <div
            class={`mt-6 space-y-4 ${props.purchase.items.length > 3 ? "md:min-h-32 md:flex-1 md:overflow-y-auto md:pr-2 md:pb-2 md:contain-[size]" : ""}`}
            role="region"
            aria-label="Itens do pedido"
            tabindex={props.purchase.items.length > 3 ? 0 : undefined}
          >
            <For each={props.purchase.items}>
              {(item) => {
                const itemKey = `${item.item_type}:${item.item_id}`;

                const itemData = () => catalogData()[itemKey];

                return (
                  <div class="flex min-w-0 items-center gap-2 min-[360px]:gap-3">
                    <div class="relative shrink-0">
                      <Show
                        when={itemData()?.image}
                        fallback={
                          <div class="flex size-14 items-center justify-center rounded-xl border border-border bg-background text-muted-foreground">
                            <Show
                              when={item.item_type === "ticket"}
                              fallback={<LucideQrCode class="size-5" />}
                            >
                              <LucideTicket class="size-5" />
                            </Show>
                          </div>
                        }
                      >
                        <img
                          src={
                            resolveStorageUrl(itemData()?.image) || undefined
                          }
                          alt=""
                          width={56}
                          height={56}
                          class="size-14 rounded-xl object-cover"
                        />
                      </Show>

                      <span
                        class="absolute -bottom-2 -right-2 flex size-7 items-center justify-center rounded-full bg-primary text-primary-foreground ring-4 ring-muted"
                        title={item.item_type}
                      >
                        <Show
                          when={item.item_type === "ticket"}
                          fallback={
                            <Show
                              when={item.item_type === "product"}
                              fallback={<LucideFileText class="size-3.5" />}
                            >
                              <LucideShoppingBag class="size-3.5" />
                            </Show>
                          }
                        >
                          <LucideTicket class="size-3.5" />
                        </Show>
                      </span>
                    </div>

                    <div class="min-w-0 flex-1">
                      {/* The names come from a second request; until it
                            settles, hold the space instead of showing a
                            placeholder label that then gets replaced. */}
                      <Show
                        when={itemData() || !catalogQuery().isPending}
                        fallback={
                          <div class="space-y-1.5" aria-hidden="true">
                            <div class="h-4 w-32 animate-pulse rounded bg-background/70" />
                            <div class="h-3 w-20 animate-pulse rounded bg-background/70" />
                          </div>
                        }
                      >
                        <p class="truncate text-sm font-semibold">
                          {itemData()?.name ?? "Item não identificado"}
                        </p>

                        <p class="text-xs text-muted-foreground">
                          {itemData()?.description ??
                            `${item.quantity}x unidade`}
                        </p>
                      </Show>
                    </div>

                    <span class="shrink-0 text-xs font-semibold tabular-nums min-[360px]:text-sm">
                      {formatMoney(
                        item.unit_price_cents * item.quantity,
                        props.purchase.currency,
                      )}
                    </span>
                  </div>
                );
              }}
            </For>
          </div>

          <div class="mt-6 space-y-2 border-t border-border pt-5 text-sm">
            <div class="flex justify-between">
              <span class="text-muted-foreground">Subtotal</span>

              <span>{formatMoney(subtotal(), props.purchase.currency)}</span>
            </div>
          </div>

          <div class="mt-4 flex justify-between border-t border-border pt-4 font-bold">
            <span>Total</span>

            <span class="text-xl tabular-nums">
              {formatMoney(props.purchase.total_cents, props.purchase.currency)}
            </span>
          </div>

          <div class="mt-auto flex items-center gap-1.5 pt-8 text-xs text-muted-foreground">
            <LucideShieldCheck class="size-3.5" />
            Checkout protegido
          </div>
        </section>

        {/* Payment Status             */}
        <section class="relative flex min-w-0 flex-col items-center justify-center overflow-visible rounded-b-[calc(0.75rem-2px)] border-t border-dashed border-border px-4 py-8 text-center sm:px-10 sm:py-8 md:py-5 md:rounded-r-[calc(0.75rem-2px)] md:rounded-bl-none md:rounded-tl-none md:border-t-0 md:border-l min-[360px]:px-8">
          <span class="pointer-events-none z-50 absolute -top-3.5 left-1/2 size-7 -translate-x-1/2 rounded-full bg-background md:-left-3.5 md:top-1/2 md:-translate-y-1/2 md:translate-x-0" />

          <div
            class={`relative flex size-20 md:size-14 items-center justify-center rounded-full ${tone()}`}
          >
            <span class="absolute -inset-4 z-0 rounded-full bg-current opacity-10 blur-xl" />

            {renderStatusIcon()}
          </div>

          <h1 class="mt-3 text-xl font-extrabold leading-tight tracking-tight min-[360px]:text-[22px]">
            {heading()}
          </h1>

          <div class="mt-1.5 max-w-md text-sm leading-relaxed text-muted-foreground">
            <p>{body()}</p>
          </div>

          {/* PIX                             */}
          <div class="mt-3 flex w-full max-w-md items-center justify-center">
            <Show
              when={isPixPending() && !deadlineReached()}
              fallback={
                <Show when={isPending() && !deadlineReached()} fallback={null}>
                  <p class="text-sm text-muted-foreground">
                    Pagamento em processamento.
                  </p>
                </Show>
              }
            >
              <div class="w-full space-y-3">
                <div class="space-y-2">
                  <Show when={remaining() !== null}>
                    <div class="flex flex-wrap items-baseline justify-center gap-x-2 text-sm text-muted-foreground">
                      <p class="text-sm text-muted-foreground">
                        Tempo restante para pagar
                      </p>
                      <p
                        role="timer"
                        aria-label="Tempo restante da reserva"
                        class="text-base font-semibold tabular-nums text-foreground"
                      >
                        {reservationClock(remaining() ?? 0)}
                      </p>
                    </div>
                  </Show>
                  <div class="mx-auto flex size-36 items-center justify-center rounded-2xl border border-border p-3 min-[360px]:size-44 md:size-36">
                    <Show
                      when={props.purchase.qr_code_base64}
                      fallback={
                        <Show
                          when={qrImage()}
                          fallback={
                            <LucideQrCode class="size-full text-foreground" />
                          }
                        >
                          <img
                            src={qrImage()}
                            alt="QR Code Pix"
                            width={176}
                            height={176}
                            class="size-full"
                          />
                        </Show>
                      }
                    >
                      <img
                        src={`data:image/png;base64,${props.purchase.qr_code_base64}`}
                        alt="QR Code Pix"
                        width={176}
                        height={176}
                        class="size-full"
                      />
                    </Show>
                  </div>
                </div>
                <div class="flex items-center justify-center gap-1.5 text-xs text-muted-foreground">
                  <LucideClock3 class="size-3.5" />
                  Aguardando confirmação do pagamento
                </div>

                <Show when={props.purchase.qr_code}>
                  <Button
                    variant="outline"
                    class="w-full"
                    onClick={async () => {
                      setCopyError(undefined);
                      setCopied(false);
                      try {
                        await navigator.clipboard.writeText(
                          props.purchase.qr_code ?? "",
                        );
                        setCopied(true);
                        clearTimeout(copyTimer);
                        copyTimer = setTimeout(() => setCopied(false), 1800);
                      } catch {
                        setCopyError(
                          "Não foi possível copiar. Selecione o código abaixo ou use o QR Code no aplicativo do banco.",
                        );
                      }
                    }}
                  >
                    <Show
                      when={copied()}
                      fallback={
                        <>
                          <LucideCopy class="size-3.5 shrink-0" />
                          Copiar código Pix
                        </>
                      }
                    >
                      Copiado
                    </Show>
                  </Button>
                </Show>
                <Show when={copyError()}>
                  <div role="alert" class="space-y-2 text-left text-sm">
                    <p>{copyError()}</p>
                    <p class="select-all break-all rounded border border-border p-3">
                      {props.purchase.qr_code}
                    </p>
                  </div>
                </Show>
              </div>
            </Show>
          </div>

          <div class="mt-3 flex w-full max-w-md flex-wrap items-center justify-center gap-x-3 gap-y-1 border-t border-border pt-3 text-xs text-muted-foreground">
            <div class="inline-flex gap-1">
              <span class="sr-only">Forma de pagamento</span>

              <span class="font-medium text-foreground">
                {paymentLabel(props.purchase)}
              </span>
            </div>

            <div class="inline-flex gap-1">
              <span class="sr-only">Pedido realizado em</span>

              <span class="font-medium text-foreground">
                {new Date(
                  props.purchase.created_at ?? props.purchase.expires_at,
                ).toLocaleString("pt-BR", {
                  dateStyle: "short",
                  timeStyle: "short",
                })}
              </span>
            </div>

            <div class="inline-flex gap-1">
              <span class="sr-only">Pedido</span>

              <span class="font-mono">
                #{props.purchase.purchase_id.slice(0, 8)}
              </span>
            </div>
          </div>

          <div class="mt-3 flex w-full max-w-md flex-col gap-2 md:flex-row md:flex-wrap">
            <Show when={deadlineReached()}>
              <Button
                variant="outline"
                class="w-full"
                onClick={() => props.onRefresh?.()}
              >
                Verificar pagamento
              </Button>
            </Show>
            <Link
              to="/profile"
              search={{ tab: "purchases" }}
              class={buttonVariants({
                class:
                  props.purchase.status === "approved"
                    ? "min-h-11 w-full"
                    : "min-h-11 w-full flex-none md:w-auto md:flex-1",
              })}
            >
              {props.purchase.status === "approved"
                ? "Ver minhas compras"
                : "Acompanhar minhas compras"}
            </Link>
            <Show
              when={props.purchase.status === "approved"}
              fallback={
                <Show
                  when={event()}
                  fallback={
                    <Link
                      to="/events"
                      class={buttonVariants({
                        variant: "outline",
                        class: "min-h-11 w-full flex-none md:w-auto md:flex-1",
                      })}
                    >
                      Ver eventos
                    </Link>
                  }
                >
                  {(loaded) => (
                    <Link
                      to="/events/$slug"
                      params={{ slug: loaded().slug }}
                      search={{ edition: props.purchase.edition_id }}
                      class={buttonVariants({
                        variant: "outline",
                        class: "min-h-11 w-full flex-none md:w-auto md:flex-1",
                      })}
                    >
                      {["expired", "failed", "rejected", "cancelled"].includes(
                        props.purchase.status,
                      )
                        ? "Conferir ingressos novamente"
                        : "Voltar ao evento"}
                    </Link>
                  )}
                </Show>
              }
            >
              <Button
                variant="outline"
                class="min-h-11 w-full flex-none md:w-auto md:flex-1"
                disabled={downloading()}
                onClick={downloadReceipt}
              >
                {downloading() ? "Preparando recibo…" : "Baixar recibo"}
              </Button>
              <Link
                to="/"
                class={buttonVariants({
                  variant: "outline",
                  class: "min-h-11 w-full flex-none md:w-auto md:flex-1",
                })}
              >
                Voltar ao início
              </Link>
              <Show when={receiptError()}>
                <p role="alert" class="w-full text-sm">
                  Não foi possível baixar o recibo. Tente novamente.
                </p>
              </Show>
            </Show>
            <Show when={isPending()}>
              <p class="w-full text-xs text-muted-foreground">
                O pedido continua pendente ao sair desta tela.
              </p>
            </Show>
          </div>
        </section>
      </div>
    </div>
  );
}

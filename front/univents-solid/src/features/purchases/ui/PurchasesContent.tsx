import { ProfileCollection } from "@/shared/ui/ProfileCollection";
import { buttonVariants } from "@trieoh/ui-solid";
import { checkoutEventQueryOptions } from "../api/checkout-event";
import { For, Show } from "solid-js";
import type { JSX } from "@solidjs/web";
import type { Purchase } from "@trieoh/univents-api/schemas";
import { Link } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import { QueryBoundary } from "@/shared/ui/QueryBoundary";
import { myPurchasesQueryOptions } from "../api";
import ShoppingBagIcon from "~icons/lucide/shopping-bag";

const ShoppingBag = ShoppingBagIcon as unknown as () => JSX.Element;

const money = (cents: number, currency: string) =>
  new Intl.NumberFormat("pt-BR", { style: "currency", currency }).format(
    cents / 100,
  );

const status: Record<string, [string, string]> = {
  approved: ["Confirmado", "text-emerald-600 dark:text-emerald-500"],
  pending: ["Pendente", "text-amber-600 dark:text-amber-500"],
  refunded: ["Reembolsado", "text-violet-600 dark:text-violet-500"],
  cancelled: ["Cancelado", "text-muted-foreground"],
  expired: ["Expirado", "text-muted-foreground"],
  failed: ["Falhou", "text-destructive"],
  rejected: ["Recusado", "text-destructive"],
};

export function PurchasesContent() {
  const purchasesQuery = useQuery(() => myPurchasesQueryOptions());

  return (
    <QueryBoundary
      query={purchasesQuery}
      what="suas compras"
      skeleton={
        <div class="grid gap-3">
          <div class="h-17 animate-pulse rounded-md bg-muted" />
          <div class="h-17 animate-pulse rounded-md bg-muted" />
        </div>
      }
    >
      {(loaded) => (
        <Show
          when={loaded().purchases.length}
          fallback={
            <div class="rounded-md border border-dashed border-border p-10 text-center">
              <h2 class="font-semibold">Você ainda não possui compras</h2>
              <p class="mt-2 text-sm text-muted-foreground">
                Ingressos, produtos e atividades aparecerão aqui.
              </p>
              <Link
                to="/events"
                class={buttonVariants({ variant: "outline", class: "mt-4" })}
              >
                Explorar eventos
              </Link>
            </div>
          }
        >
          <ProfileCollection
            items={loaded().purchases}
            itemLabel="compras"
            filterLabel="Todos os status"
            filters={Object.entries(status).map(([value, [label]]) => ({
              value,
              label,
            }))}
            filterBy={(purchase) => purchase.status}
            searchPlaceholder="Buscar pelo número do pedido"
            searchFields={["purchase_id"]}
            renderItems={(slice) => (
              <div class="grid gap-3 sm:grid-cols-2">
                <For each={slice}>
                  {(purchase) => <OrderCard purchase={purchase} />}
                </For>
              </div>
            )}
          />
        </Show>
      )}
    </QueryBoundary>
  );
}

function OrderCard(props: { purchase: Purchase }) {
  const event = useQuery(() =>
    checkoutEventQueryOptions(props.purchase.edition_id),
  );
  const tone = () =>
    status[props.purchase.status] ?? [
      props.purchase.status,
      "text-muted-foreground",
    ];

  const date = () =>
    new Intl.DateTimeFormat("pt-BR", {
      day: "2-digit",
      month: "2-digit",
      year: "numeric",
    }).format(new Date(props.purchase.created_at ?? props.purchase.expires_at));

  const payment = () =>
    props.purchase.payment_method === "pix"
      ? "Pix"
      : props.purchase.total_cents === 0
        ? ""
        : "Cartão";

  const quantity = () =>
    props.purchase.items.reduce((sum, item) => sum + item.quantity, 0);
  const itemCount = () =>
    `${quantity()} ${quantity() === 1 ? "item" : "itens"}`;

  const isFree = () => props.purchase.total_cents === 0;

  return (
    <Link
      to="/checkouts/$purchaseId"
      params={{ purchaseId: props.purchase.purchase_id }}
      class="block min-w-0"
    >
      <article class="flex min-w-0 gap-2 rounded-md border border-border bg-card p-3 shadow-sm transition hover:-translate-y-0.5 hover:border-primary/50 hover:shadow-md sm:gap-3 sm:p-4">
        <span class="flex size-9 shrink-0 items-center justify-center rounded-md bg-primary/10 text-primary">
          <ShoppingBag />
        </span>

        <div class="min-w-0 flex-1">
          <div class="flex flex-wrap items-baseline gap-x-2 gap-y-1">
            <h3 class="w-full min-w-0 text-sm font-semibold text-foreground wrap-anywhere sm:w-auto sm:flex-1">
              {event().data?.name ?? "Pedido"}
            </h3>
            <span class={`shrink-0 text-xs font-medium ${tone()[1]}`}>
              {tone()[0]}
            </span>
          </div>

          <div class="mt-1 flex flex-wrap items-baseline justify-between gap-x-2 gap-y-1">
            <p class="min-w-0 text-xs text-muted-foreground wrap-anywhere">
              {date()} · {itemCount()}
              {payment() && ` · ${payment()}`}
            </p>
            <Show
              when={!isFree()}
              fallback={
                <span class="shrink-0 text-xs font-medium text-muted-foreground">
                  Gratuito
                </span>
              }
            >
              <strong class="shrink-0 text-sm text-primary">
                {money(props.purchase.total_cents, props.purchase.currency)}
              </strong>
            </Show>
          </div>
        </div>
      </article>
    </Link>
  );
}

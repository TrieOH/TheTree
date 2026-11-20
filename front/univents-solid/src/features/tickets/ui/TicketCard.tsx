import type { MyTicket, TicketType } from "@trieoh/univents-api/schemas";
import type { JSX } from "@solidjs/web";
import { untrack } from "solid-js";
import CheckIcon from "~icons/lucide/check";
import UsersIcon from "~icons/lucide/users";
import StarIcon from "~icons/lucide/star";
import TicketIcon from "~icons/lucide/ticket-check";
import { useCart } from "@/features/products/hooks/use-cart";

const Check = CheckIcon as unknown as () => JSX.Element;
const Users = UsersIcon as unknown as () => JSX.Element;
const Star = StarIcon as unknown as () => JSX.Element;
const Ticket = TicketIcon as unknown as () => JSX.Element;

const price = (cents: number) =>
  cents === 0
    ? "Grátis"
    : new Intl.NumberFormat("pt-BR", {
      style: "currency",
      currency: "BRL",
    }).format(cents / 100);

/**
 * One benefit per line. A one-line description ("A, B e C") is split on commas
 * and a final "e", ignoring what is inside parentheses.
 */
function splitPerks(text: string): string[] {
  const lines = text
    .split(/\r?\n/)
    .map((line) => line.replace(/^\s*[-•*]\s*/, "").trim())
    .filter(Boolean);
  const parts =
    lines.length > 1
      ? lines
      : (lines[0] ?? "")
          .split(/[,;](?![^(]*\))/)
          .map((part) => part.trim())
          .filter(Boolean);
  const last = parts.at(-1);
  if (lines.length <= 1 && last) {
    const [head, ...rest] = last.split(/\s+e\s+(?![^(]*\))/);
    if (rest.length === 1) parts.splice(-1, 1, head, rest[0]);
  }
  return parts.map((part) => part.charAt(0).toUpperCase() + part.slice(1));
}

export function TicketCard(props: {
  ticket: TicketType;
  featured?: boolean;
  stock?: number | null;
  editionId: string;
  heldTicket?: MyTicket | null;
}) {
  const cart = useCart(untrack(() => props.editionId));
  const free = () => props.ticket.price_cents === 0;
  const soldOut = () =>
    props.stock === 0 ||
    (props.stock === undefined && props.ticket.max_quantity === 0);
  const held = () => props.heldTicket?.ticket_type.id === props.ticket.id;
  const inCart = () =>
    cart
      .items()
      .some((item) => item.type === "ticket" && item.id === props.ticket.id);
  const anotherTicket = () =>
    cart
      .items()
      .some((item) => item.type === "ticket" && item.id !== props.ticket.id);

  const perks = () => splitPerks(props.ticket.description ?? "");

  return (
    <article
      class={`relative flex h-full w-full flex-col rounded-2xl border p-4 transition-shadow duration-300 hover:shadow-md ${props.featured
        ? "border-primary bg-primary/4 shadow-lg shadow-primary/5 ring-1 ring-primary lg:-my-3"
        : "border-border/60 bg-card"
        }`}
    >
      <span
        class={`absolute right-0 top-0 inline-flex items-center gap-1 rounded-bl-xl rounded-tr-2xl px-3 py-1 text-[10px] font-bold uppercase tracking-wide ${held()
          ? "bg-amber-500 text-white"
          : free()
            ? "bg-emerald-500 text-white"
            : "bg-primary text-primary-foreground"
          }`}
      >
        <span class="size-3 [&>svg]:size-3 [&>svg]:fill-current">
          {held() || free() ? <Check /> : <Star />}
        </span>
        {held() ? "Seu ingresso" : free() ? "Gratuito" : "Pago"}
      </span>
      <h3 class="pr-20 text-sm font-semibold text-muted-foreground">
        {props.ticket.name}
      </h3>
      <p
        class={`mt-1 text-3xl font-bold tracking-tight ${free() ? "text-emerald-600 dark:text-emerald-400" : "text-foreground"
          }`}
      >
        {price(props.ticket.price_cents)}
      </p>
      {props.stock !== undefined && (
        <p
          class={`mt-2 inline-flex w-fit items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-semibold ${soldOut()
            ? "bg-muted text-muted-foreground"
            : props.stock !== null && props.stock <= 10
              ? "bg-amber-500/15 text-amber-700 dark:text-amber-400"
              : "bg-emerald-500/10 text-emerald-700 dark:text-emerald-400"
            }`}
        >
          <span class="size-3.5 [&>svg]:size-3.5"><Users /></span>
          {props.stock === null
            ? "Vagas disponíveis"
            : soldOut()
              ? "Esgotado"
              : props.stock <= 10
                ? `Últimas ${props.stock} vaga${props.stock === 1 ? "" : "s"}`
                : `${props.stock} disponíveis`}
        </p>
      )}
      {perks().length > 0 && (
        <ul class="mt-3 space-y-1">
          {perks().slice(0, 4).map((perk) => (
            <li class="flex items-start gap-2 text-[13px] leading-snug text-muted-foreground">
              <span class="mt-0.5 size-4 shrink-0 text-primary [&>svg]:size-4">
                <Check />
              </span>
              <span>{perk}</span>
            </li>
          ))}
        </ul>
      )}
      <div class="min-h-4 flex-1" />
      <button
        type="button"
        disabled={soldOut() || held() || anotherTicket()}
        class={`inline-flex h-9 w-full items-center justify-center gap-2 rounded-md px-3 text-xs font-semibold ${soldOut() || held() || anotherTicket()
          ? "bg-muted text-muted-foreground"
          : "bg-primary text-primary-foreground"
          }`}
        onClick={() =>
          untrack(() =>
            cart.add({
              id: props.ticket.id,
              type: "ticket",
              name: props.ticket.name,
              price_cents: props.ticket.price_cents,
              stock: props.stock ?? props.ticket.max_quantity ?? null,
            })
          )
        }
      >
        <span class="size-4">
          <Ticket />
        </span>
        {held()
          ? "Ingresso atual"
          : anotherTicket()
            ? "Limite de 1 ingresso"
            : soldOut()
              ? "Esgotado"
              : inCart()
                ? "Adicionado"
                : "Adicionar ao carrinho"}
      </button>
    </article>
  );
}

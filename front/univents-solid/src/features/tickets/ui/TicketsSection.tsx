import type {
  MyTicket,
  StoreStockItem,
  TicketType,
} from "@trieoh/univents-api/schemas";
import { For, Show, createMemo } from "solid-js";
import { Link } from "@tanstack/solid-router";
import ArrowRightIcon from "~icons/lucide/arrow-right";
import type { JSX } from "@solidjs/web";
import { buttonVariants } from "@trieoh/ui-solid";

const ArrowRight = ArrowRightIcon as unknown as () => JSX.Element;

import { TicketCard } from "./TicketCard";

export function TicketsSection(props: {
  tickets: TicketType[];
  stock: StoreStockItem[];
  eventSlug: string;
  editionId: string;
  heldTicket: MyTicket | null;
}) {
  const stock = createMemo(
    () => new Map(props.stock.map((item) => [item.id, item.stock])),
  );
  return (
    <Show when={props.tickets.length > 0}>
      <section class="w-full py-8">
        <div class="mb-6 text-center">
          <h2 class="text-2xl font-semibold tracking-tight text-foreground sm:text-3xl">
            Ingressos
          </h2>
          <p class="mx-auto mt-2 max-w-xl text-sm leading-relaxed text-muted-foreground">
            Escolha o tipo de ingresso que melhor se encaixa na sua experiência no evento.
          </p>
        </div>
        <div class="mx-auto grid grid-cols-[repeat(auto-fit,minmax(min(100%,16rem),20rem))] items-stretch justify-center gap-4">
          <For each={props.tickets.slice(0, 3)}>
            {(ticket, index) => (
              <TicketCard
                ticket={ticket}
                editionId={props.editionId}
                stock={stock().get(ticket.id)}
                featured={props.tickets.length > 2 && index() === 1}
                heldTicket={props.heldTicket}
              />
            )}
          </For>
        </div>
        <div class="mt-6 text-center">
          <Link
            class={buttonVariants({ variant: "ghost", size: "sm" })}
            to="/events/$slug/store"
            params={{ slug: props.eventSlug }}
            search={{ tab: "tickets", edition: props.editionId }}
          >
            Ver todos os ingressos
            <ArrowRight />
          </Link>
        </div>
      </section>
    </Show>
  );
}

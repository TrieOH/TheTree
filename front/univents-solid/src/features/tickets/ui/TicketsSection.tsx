import type {
  MyTicket,
  StoreStockItem,
  TicketType,
} from "@trieoh/univents-api/schemas";
import { For, Show, createMemo } from "solid-js";
import { Link } from "@tanstack/solid-router";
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
      <section class="w-full py-6">
        <div class="mx-auto grid max-w-5xl justify-items-center gap-4 sm:grid-cols-2 lg:grid-cols-3">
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
            class="text-sm font-semibold text-primary"
            to="/events/$slug/store"
            params={{ slug: props.eventSlug }}
            search={{ tab: "tickets" }}
          >
            Ver todos os ingressos →
          </Link>
        </div>
      </section>
    </Show>
  );
}

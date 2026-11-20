import { useQuery, useQueryClient } from "@trieoh/front-core-solid";
import type {
  MyParticipation,
  MyTicket,
  Product,
  ProductVariant,
  Program,
  ProgramOccurrence,
  StoreStockItem,
  TicketType,
} from "@trieoh/univents-api/schemas";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Tabs } from "@trieoh/ui-solid";
import { Show, createSignal, untrack } from "solid-js";
import {
  productsQueryOptions,
  productVariantsQueryOptions,
  storeStockQueryOptions,
} from "@/features/products/api";
import { useInventoryStream } from "@/features/products/hooks/use-inventory-stream";
import { eventKeys } from "@/features/events/api/query-keys";
import { ProductsSection } from "@/features/products/ui/ProductsSection";
import { degradeTo } from "@/shared/lib/degrade";
import { QueryBoundary } from "@/shared/ui/QueryBoundary";
import {
  myParticipationsQueryOptions,
  occurrencesQueryOptions,
  programsQueryOptions,
} from "@/features/programs/api";
import { ProgramSection } from "@/features/programs/ui/ProgramSection";
import {
  myTicketQueryOptions,
  ticketsQueryOptions,
} from "@/features/tickets/api";
import { TicketsSection } from "@/features/tickets/ui/TicketsSection";

export function EventCatalog(props: { editionId: string; eventSlug: string }) {
  const queryClient = useQueryClient();
  const { isAuthenticated } = useAuth();
  const catalogQuery = useQuery(() => ({
    queryKey: eventKeys.catalog(props.editionId, isAuthenticated()),
    queryFn: async () => {
      const authenticated = isAuthenticated();
      const [
        tickets,
        programs,
        occurrences,
        products,
        stock,
        heldTicket,
        participations,
      ] = await Promise.all([
        queryClient.fetchQuery(ticketsQueryOptions(props.editionId)),
        queryClient.fetchQuery(programsQueryOptions(props.editionId)),
        queryClient.fetchQuery(occurrencesQueryOptions(props.editionId)),
        queryClient.fetchQuery(productsQueryOptions(props.editionId)),
        queryClient.fetchQuery(storeStockQueryOptions(props.editionId)),
        // Personal data goes through the session: an auth outage must not hide
        // the public catalog.
        authenticated
          ? degradeTo(queryClient.fetchQuery(myTicketQueryOptions(props.editionId)), null)
          : null,
        authenticated
          ? degradeTo(queryClient.fetchQuery(myParticipationsQueryOptions(props.editionId)), [])
          : [],
      ]);
      const productsWithVariants = await Promise.all(
        products.map(async (product) => ({
          product,
          variants: await queryClient.fetchQuery(
            productVariantsQueryOptions(product.id),
          ),
        })),
      );
      return {
        tickets,
        programs,
        occurrences,
        productsWithVariants,
        stock,
        heldTicket,
        participations,
        authenticated,
      };
    },
  }));

  return (
    <QueryBoundary
      query={catalogQuery}
      what="ingressos, programação e produtos"
      skeleton={<CatalogSkeleton />}
    >
      {(loaded) => (
        <LiveCatalog
          editionId={props.editionId}
          eventSlug={props.eventSlug}
          catalog={loaded()}
        />
      )}
    </QueryBoundary>
  );
}

function LiveCatalog(props: {
  editionId: string;
  eventSlug: string;
  catalog: Catalog;
}) {
  const { editionId, initialStock } = untrack(() => ({ editionId: props.editionId, initialStock: props.catalog.stock }));

  const stock = useInventoryStream(editionId, initialStock);

  const sections = () => {
    const items: { id: CatalogTab; label: string; count?: number }[] = [];
    if (props.catalog.tickets.length > 0)
      items.push({ id: "tickets", label: "Ingressos", count: props.catalog.tickets.length });
    if (props.catalog.occurrences.length > 0)
      items.push({ id: "program", label: "Programação" });
    const products = props.catalog.productsWithVariants.filter(
      ({ variants }) => variants.length > 0,
    );
    if (products.length > 0)
      items.push({ id: "products", label: "Produtos", count: products.length });
    return items;
  };
  const [tab, setTab] = createSignal<CatalogTab>();
  const active = () => tab() ?? sections()[0]?.id;

  return (
    <Show when={sections().length > 0}>
      <div class="mt-8">
        <Tabs
          ariaLabel="Seções do evento"
          fullWidth
          items={sections()}
          value={active()}
          onChange={setTab}
        />
        <Show when={active() === "tickets"}>
          <TicketsSection
            tickets={props.catalog.tickets}
            stock={stock()}
            eventSlug={props.eventSlug}
            editionId={props.editionId}
            heldTicket={props.catalog.heldTicket}
          />
        </Show>
        <Show when={active() === "program"}>
          <ProgramSection
            programs={props.catalog.programs}
            occurrences={props.catalog.occurrences}
            eventSlug={props.eventSlug}
            editionId={props.editionId}
            authenticated={props.catalog.authenticated}
            heldTicket={props.catalog.heldTicket}
            participations={props.catalog.participations}
          />
        </Show>
        <Show when={active() === "products"}>
          <ProductsSection
            products={props.catalog.productsWithVariants}
            stock={stock()}
            eventSlug={props.eventSlug}
            editionId={props.editionId}
          />
        </Show>
      </div>
    </Show>
  );
}

type CatalogTab = "tickets" | "program" | "products";

type Catalog = {
  tickets: TicketType[];
  programs: Program[];
  occurrences: ProgramOccurrence[];
  productsWithVariants: { product: Product; variants: ProductVariant[] }[];
  stock: StoreStockItem[];
  heldTicket: MyTicket | null;
  participations: MyParticipation[];
  authenticated: boolean;
};

function CatalogSkeleton() {
  return (
    <div class="grid gap-4 py-10 sm:grid-cols-3">
      <div class="h-48 animate-pulse rounded-2xl bg-muted" />
      <div class="h-48 animate-pulse rounded-2xl bg-muted" />
      <div class="h-48 animate-pulse rounded-2xl bg-muted" />
    </div>
  );
}

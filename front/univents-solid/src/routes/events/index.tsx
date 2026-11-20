import { createFileRoute, useNavigate } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import {
  EmptyState,
  PaginatedContainer,
  type SortState,
} from "@trieoh/ui-solid";
import type { Event } from "@trieoh/univents-api/schemas";
import type { JSX } from "@solidjs/web";
import { For, createSignal } from "solid-js";
import CalendarIcon from "~icons/lucide/calendar";
import { allPublicEventsQueryOptions } from "@/features/events/api";
import { Schema, createSchema } from "@/shared/lib/effect-schema";
import { EventCard } from "@/widgets/landing/ui/EventCard";
import Logo from "@/shared/ui/Logo";
import { QueryBoundary } from "@/shared/ui/QueryBoundary";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";

const Calendar = CalendarIcon as unknown as (props: {
  class?: string;
}) => JSX.Element;

// `q` keeps the search in the URL, so it survives reloads and can be shared; the
// home search lands here with it already filled in.
const searchSchema = createSchema(
  Schema.Struct({ q: Schema.optional(Schema.String) }),
);

export const Route = createFileRoute("/events/")({
  validateSearch: (search) => searchSchema.parse(search),
  loader: () => warmQuery(appQueryClient, allPublicEventsQueryOptions()),
  head: () => ({ meta: [{ title: "Eventos - Univents" }] }),
  component: EventsPage,
});

function EventsPage() {
  const eventsQuery = useQuery(() => allPublicEventsQueryOptions());
  const search = Route.useSearch();
  const navigate = useNavigate();
  const [sort, setSort] = createSignal<SortState<Event>>({
    field: "created_at",
    direction: "desc",
  });

  const setQuery = (value: string) =>
    void navigate({
      to: "/events",
      search: value.trim() ? { q: value } : {},
      replace: true,
    } as never);

  // The shell never remounts: the header and the page title stay put while the
  // body goes skeleton -> list, instead of swapping one whole page for another.
  return (
    <div class="min-h-screen bg-background pb-24">
      <header class="sticky top-0 z-30 border-b border-border bg-background/80 backdrop-blur-xl">
        <div class="mx-auto flex h-14 max-w-6xl items-center gap-3 px-4 sm:px-6 lg:px-8">
          <div class="size-8">
            <Logo home variant="icon" imgClassName="object-left" />
          </div>
          <h1 class="border-l border-border pl-3 text-lg font-semibold md:text-xl">
            Eventos
          </h1>
        </div>
      </header>
      <main class="mx-auto max-w-6xl px-4 py-8 sm:px-6 md:py-12 lg:px-8">
        <QueryBoundary
          query={eventsQuery}
          what="os eventos"
          skeleton={
            <div class="grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-3">
              <For each={[1, 2, 3, 4, 5, 6]}>
                {() => (
                  <div class="aspect-4/3 animate-pulse rounded-2xl bg-muted" />
                )}
              </For>
            </div>
          }
        >
          {(events) => (
            <PaginatedContainer<Event>
              items={events()}
              layout="grid"
              minItemWidth="16rem"
              maxRows={(columns) => (columns === 1 ? 6 : 3)}
              gap="4"
              sort={sort()}
              onSortChange={setSort}
              sortFields={[
                {
                  key: "created_at",
                  label: "Publicação",
                  ascLabel: "Mais antigos primeiro",
                  descLabel: "Mais recentes primeiro",
                  comparator: (a, b) => a.created_at.localeCompare(b.created_at),
                },
                {
                  key: "full_name",
                  label: "Nome",
                  ascLabel: "A → Z",
                  descLabel: "Z → A",
                },
              ]}
              filterValue={search().q ?? ""}
              onFilterChange={setQuery}
              filterFields={["full_name", "acronym", "description"]}
              filterPlaceholder="Buscar eventos pelo nome ou sigla..."
              itemLabel="eventos"
              renderItems={(slice, options) => (
                <For each={slice}>
                  {(event, index) => (
                    <EventCard
                      event={event}
                      index={index()}
                      animate={options.animate}
                    />
                  )}
                </For>
              )}
              emptyState={
                <EmptyState
                  class="border-0 bg-transparent px-0 py-4 shadow-none"
                  icon={<Calendar class="size-6" />}
                  title="Nenhum evento encontrado"
                  description={
                    search().q
                      ? "Nenhum evento tem esse nome ou sigla. Tente outro termo."
                      : "Assim que novos eventos forem publicados, eles aparecem aqui."
                  }
                />
              }
            />
          )}
        </QueryBoundary>
      </main>
    </div>
  );
}

import CalendarDays from "~icons/lucide/calendar-days";
import { Button, EmptyState, PaginatedContainer, type SortState } from "@trieoh/ui-solid";
import { Link, createFileRoute } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import type { JSX } from "@solidjs/web";
import { For, Show, createMemo, createSignal, untrack } from "solid-js";
import ArrowLeftIcon from "~icons/lucide/arrow-left";
import { allPublicEditionsQueryOptions } from "@/features/editions/api";
import type { EditionI } from "@/features/editions/model";
import { EditionArchiveCard } from "@/features/editions/ui/EditionArchiveCard";
import { selectPublicEdition } from "@/features/editions/model/public-edition";
import { publicEventBySlugQueryOptions } from "@/features/events/api";
import type { EventI } from "@/features/events/model";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";
import { PageNotice } from "@/shared/ui/PageNotice";
import { QueryBoundary } from "@/shared/ui/QueryBoundary";

const ArrowLeft = ArrowLeftIcon as unknown as () => JSX.Element;

export const Route = createFileRoute("/events/$slug/editions")({
  staticData: { publicFooter: true },
  loader: ({ params }) =>
    warmQuery(appQueryClient, publicEventBySlugQueryOptions(params.slug)),
  head: ({ params }) => ({
    meta: [{ title: `Edições ${params.slug} - Univents` }],
  }),
  validateSearch: (search: Record<string, unknown>): { q?: string; status?: "future" | "past" } => ({
    q: typeof search.q === "string" ? search.q : undefined,
    status: search.status === "future" || search.status === "past" ? search.status : undefined,
  }),
  component: EditionsPage,
});

function EditionsPage() {
  const params = Route.useParams();
  const eventQuery = useQuery(() => publicEventBySlugQueryOptions(params().slug));
  return (
    <QueryBoundary
      query={eventQuery}
      what="este evento"
      skeleton={<Shell title={<div class="h-9 w-48 animate-pulse rounded bg-muted" />} />}
      notFound={<PageNotice title="Evento não encontrado" />}
    >
      {(event) => (
        <Show when={event()} keyed fallback={<PageNotice title="Evento não encontrado" />}>
          {(loaded) => <EditionsContent event={loaded} />}
        </Show>
      )}
    </QueryBoundary>
  );
}

function EditionsContent(props: { event: EventI }) {
  const event = untrack(() => props.event);
  const editionsQuery = useQuery(() => allPublicEditionsQueryOptions(event.id));
  return (
    <Shell
      slug={event.slug}
      title={
        <>
          <div class="flex items-center gap-3 min-w-0 text-xs font-semibold uppercase tracking-[0.14em] text-primary">
            <span class="h-px w-6 shrink-0 bg-primary/50" /><span class="min-w-0 wrap-break-word">{event.full_name}</span>
          </div>
          <div class="mt-3 grid gap-3 sm:mt-5 sm:gap-5 md:grid-cols-[1.3fr_1fr] md:items-end">
            <h1 class="max-w-2xl text-3xl font-semibold leading-[1.05] tracking-tighter sm:text-6xl lg:text-7xl"><span class="sm:hidden">Todas as edições</span><span class="hidden sm:inline">Um evento.<br /><span class="text-muted-foreground">Muitas histórias.</span></span></h1>
            <p class="max-w-sm text-sm leading-relaxed text-muted-foreground sm:text-base md:justify-self-end">Veja os próximos encontros e revisite a programação e os detalhes das edições anteriores.</p>
          </div>
        </>
      }
    >
      <QueryBoundary
        query={editionsQuery}
        what="as edições"
        skeleton={
          <div class="grid gap-3 md:grid-cols-2">
            <For each={[1, 2, 3, 4]}>
              {() => <div class="h-40 animate-pulse rounded-2xl bg-muted" />}
            </For>
          </div>
        }
      >
        {(editions) => <EditionGroups editions={editions()} eventSlug={event.slug} />}
      </QueryBoundary>
    </Shell>
  );
}

const STATUS_FILTERS = [
  { value: "all", label: "Todas" },
  { value: "future", label: "Próximas" },
  { value: "past", label: "Anteriores" },
] as const;

function EditionGroups(props: { editions: EditionI[]; eventSlug: string }) {
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  const featured = createMemo(() => selectPublicEdition(props.editions));
  const catalog = createMemo(() => props.editions.filter((edition) => edition.status !== "active"));
  const filtered = createMemo(() => catalog().filter((edition) => !search().status || edition.status === search().status));
  const [sort, setSort] = createSignal<SortState<EditionI>>({ field: "starts_at", direction: "desc" });
  const setQuery = (q: string) => void navigate({ search: (previous) => ({ ...previous, q: q || undefined }), replace: true, resetScroll: false });
  const setStatus = (status: typeof STATUS_FILTERS[number]["value"]) => void navigate({ search: (previous) => ({ ...previous, status: status === "all" ? undefined : status }), replace: true, resetScroll: false });

  return (
    <div class="space-y-7 sm:space-y-9">
      <Show when={featured()} keyed>
        {(edition) => (
          <section aria-label="Edição em destaque">
            <h2 class="mb-3 text-xs font-semibold uppercase tracking-wider text-muted-foreground">{edition.status === "active" ? "Acontecendo agora" : edition.status === "future" ? "Próximo encontro" : "Última edição"}</h2>
            <EditionArchiveCard edition={edition} eventSlug={props.eventSlug} featured />
          </section>
        )}
      </Show>
      <section aria-label="Catálogo de edições" class="border-t border-border pt-6">
        <div class="mb-4 flex items-baseline justify-between gap-3">
          <h2 class="text-xl font-semibold tracking-tight">Explore as edições</h2>
          <span class="text-xs tabular-nums text-muted-foreground">{catalog().length} no catálogo</span>
        </div>
        <div class="mb-4 flex flex-wrap gap-2" role="group" aria-label="Filtrar por status">
          <For each={STATUS_FILTERS}>
            {(filter) => (
              <Button size="sm" variant={(search().status ?? "all") === filter.value ? "default" : "outline"} aria-pressed={(search().status ?? "all") === filter.value ? "true" : "false"} onClick={() => setStatus(filter.value)} class="min-h-10 rounded-full">
                {filter.label}
              </Button>
            )}
          </For>
        </div>
        <Show when={search().status ?? "all"} keyed>
          {(_status) => (
            <PaginatedContainer<EditionI>
              items={filtered()}
              pageSize={6}
              layout="grid"
              minItemWidth="20rem"
              gap="3"
              filterValue={search().q ?? ""}
              onFilterChange={setQuery}
              filterFields={["name", "slug", "starts_at", "location_name"]}
              filterPlaceholder="Buscar por nome, ano ou local"
              itemLabel="edições"
              sort={sort()}
              onSortChange={setSort}
              sortFields={[
                { key: "starts_at", label: "Data", ascLabel: "Mais antigas primeiro", descLabel: "Mais recentes primeiro" },
                { key: "name", label: "Nome" },
              ]}
              renderItems={(slice) => (
                <For each={slice} keyed={(edition) => edition.id}>
                  {(edition) => <EditionArchiveCard edition={edition()} eventSlug={props.eventSlug} />}
                </For>
              )}
              emptyState={
                <EmptyState
                  variant="plain"
                  icon={<CalendarDays class="size-6" aria-hidden="true" />}
                  title="Nenhuma edição encontrada"
                  description="Tente outro nome, ano ou local, ou altere o filtro de status."
                  action={
                    <Button
                      variant="outline"
                      onClick={() => void navigate({ search: {}, replace: true, resetScroll: false })}
                    >
                      Limpar filtros
                    </Button>
                  }
                />
              }
            />
          )}
        </Show>
      </section>
    </div>
  );
}

function Shell(props: { slug?: string; title: JSX.Element; children?: JSX.Element }) {
  return (
    <div class="min-h-screen bg-background px-4 pb-36 pt-4 sm:px-8 md:pt-8">
      <div class="mx-auto w-full max-w-6xl">
        <Show when={props.slug}>
          {(slug) => (
            <Link
              to="/events/$slug"
              params={{ slug: slug() }}
              class="inline-flex items-center gap-2 rounded-lg px-2 py-2 text-sm font-medium text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
            >
              <ArrowLeft /> Evento
            </Link>
          )}
        </Show>
        <header class="mb-5 mt-5 border-b border-border pb-6 sm:mb-8 sm:mt-12 sm:pb-10">{props.title}</header>
        {props.children}
      </div>
    </div>
  );
}

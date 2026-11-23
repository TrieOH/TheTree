import { eventMonogram } from "@/features/events/lib/event-monogram";
import { Link } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import {
  Button,
  Card,
  DropdownMenu,
  SearchInput,
  buttonVariants,
} from "@trieoh/ui-solid";
import type { Event } from "@trieoh/univents-api/schemas";
import type { JSX } from "@solidjs/web";
import { For, Show, createSignal } from "solid-js";
import ChevronRightIcon from "~icons/lucide/chevron-right";
import CheckIcon from "~icons/lucide/check";
import SearchOffIcon from "~icons/lucide/search-x";
import SlidersIcon from "~icons/lucide/sliders-horizontal";
import { allPublicEventsQueryOptions } from "@/features/events/api";
import { matchesEventQuery } from "@/features/events/lib/event-search";
import { QueryBoundary } from "@/shared/ui/QueryBoundary";
import { resolveStorageUrl } from "@/shared/lib/storage-url";

const ChevronRight = ChevronRightIcon as unknown as (props: {
  class?: string;
}) => JSX.Element;
const Check = CheckIcon as unknown as () => JSX.Element;
const SearchOff = SearchOffIcon as unknown as () => JSX.Element;
const Sliders = SlidersIcon as unknown as (props: {
  class?: string;
}) => JSX.Element;

type Sort = "recent" | "name";
const sortLabel: Record<Sort, string> = {
  recent: "Mais recentes",
  name: "Nome (A–Z)",
};

const chipClass =
  "rounded-full border border-border px-3 py-1 text-xs text-muted-foreground transition-colors hover:bg-muted hover:text-foreground";

export function HomeHero() {
  const { isAuthenticated } = useAuth();
  const [query, setQuery] = createSignal("");
  const [sort, setSort] = createSignal<Sort>("recent");

  // The hero stops short of the viewport's bottom edge so the next
  // section peeks in: a hint that the page keeps going.
  return (
    <section
      aria-labelledby="home-title"
      class="grid min-w-0 grid-cols-[minmax(0,1fr)] items-start gap-7 sm:gap-10 pb-12 pt-6 [@media(max-height:640px)]:pb-3 lg:min-h-[calc(100svh-21rem)] lg:grid-cols-[minmax(0,1fr)_28rem] lg:gap-16 lg:pt-8"
    >
      <div class="min-w-0 space-y-6 [@media(max-height:640px)]:space-y-4">
        <h1
          id="home-title"
          class="font-heading text-4xl font-semibold leading-[1.05] tracking-tight sm:text-5xl md:text-6xl"
        >
          Descubra eventos,
          <br />
          <span class="text-muted-foreground">viva experiências.</span>
        </h1>
        <p class="max-w-xl text-base leading-relaxed text-muted-foreground [@media(max-height:640px)]:hidden">
          Veja os eventos publicados, escolha seu ingresso e acompanhe suas
          compras pela sua conta. Para explorar, você não precisa entrar.
        </p>
        <ul class="flex flex-wrap gap-2">
          <li>
            <Show
              when={isAuthenticated()}
              fallback={
                <Link to="/auth" class={chipClass}>
                  Criar conta grátis
                </Link>
              }
            >
              <Link
                to="/profile"
                search={{ tab: "purchases" }}
                class={chipClass}
              >
                Minhas compras
              </Link>
            </Show>
          </li>
          <li>
            <a href="#featured" class={chipClass}>
              Eventos em destaque
            </a>
          </li>
          <li>
            <a href="#how" class={chipClass}>
              Como funciona
            </a>
          </li>
        </ul>
        <div class="w-full min-w-0 max-w-xl">
          <div role="search" class="flex min-w-0 gap-2">
            <SearchInput
              class="min-w-0 flex-1"
              aria-label="Buscar eventos"
              placeholder="Buscar eventos pelo nome ou sigla..."
              value={query()}
              onInput={(event) => setQuery(event.currentTarget.value)}
            />
            <DropdownMenu
              ariaLabel="Ordenar eventos"
              align="end"
              width={190}
              trigger={(trigger) => (
                <Button
                  {...trigger}
                  variant="outline"
                  size="icon"
                  class="shrink-0"
                  aria-label="Ordenar eventos"
                >
                  <Sliders class="size-4" />
                </Button>
              )}
              items={(Object.keys(sortLabel) as Sort[]).map((key) => ({
                id: key,
                label: sortLabel[key],
                icon: sort() === key ? <Check /> : <span class="size-4" />,
                onSelect: () => setSort(key),
              }))}
            />
          </div>
        </div>
        <Link
          to="/events"
          search={query().trim() ? { q: query().trim() } : {}}
          class={buttonVariants({ size: "lg" })}
        >
          Explorar eventos
        </Link>
      </div>
      <FeaturedEvents query={query()} sort={sort()} />
    </section>
  );
}

const pick = (events: Event[], query: string, sort: Sort) =>
  events
    .filter((event) => matchesEventQuery(event, query))
    .sort((a, b) =>
      sort === "name"
        ? a.full_name.localeCompare(b.full_name, "pt-BR")
        : b.created_at.localeCompare(a.created_at),
    );

function FeaturedEvents(props: { query: string; sort: Sort }) {
  const eventsQuery = useQuery(allPublicEventsQueryOptions());

  return (
    <div
      id="featured"
      class="min-w-0 scroll-mt-6 lg:min-h-92 lg:[@media(max-height:640px)]:min-h-74"
    >
      <Card class="min-w-0 space-y-4 p-3 sm:p-5">
        <h2 class="text-base font-semibold">Eventos em destaque</h2>
        <QueryBoundary
          query={eventsQuery}
          what="os eventos em destaque"
          skeleton={
            <div class="space-y-3">
              <For each={[1, 2, 3, 4]}>
                {() => <div class="h-14 animate-pulse rounded-lg bg-muted" />}
              </For>
            </div>
          }
        >
          {(events) => (
            <Show
              when={pick(events(), props.query, props.sort).length > 0}
              fallback={
                <p class="flex items-center gap-2 rounded-lg border border-dashed border-border px-3 py-4 text-sm text-muted-foreground">
                  <SearchOff />
                  {props.query.trim()
                    ? "Nenhum evento com esse nome."
                    : "Ainda não há eventos publicados."}
                </p>
              }
            >
              <ul class="space-y-2">
                <For each={pick(events(), props.query, props.sort).slice(0, 4)}>
                  {(event) => (
                    <li class="[@media(max-height:640px)]:nth-[n+4]:hidden">
                      <FeaturedRow event={event} />
                    </li>
                  )}
                </For>
              </ul>
            </Show>
          )}
        </QueryBoundary>
      </Card>
    </div>
  );
}

function FeaturedRow(props: { event: Event }) {
  const logo = () => resolveStorageUrl(props.event.logo_url);

  return (
    <Link
      to="/events/$slug"
      params={{ slug: props.event.slug }}
      class="group flex min-w-0 items-center gap-2 rounded-lg border border-border p-2 sm:gap-3 sm:p-3 transition-colors hover:bg-muted"
    >
      <span class="flex size-10 shrink-0 items-center justify-center overflow-hidden rounded-lg bg-primary text-xs font-semibold text-primary-foreground">
        <Show
          when={logo()}
          fallback={eventMonogram(props.event.full_name, props.event.acronym)}
        >
          <img src={logo()} alt="" class="size-full object-cover" />
        </Show>
      </span>
      <span class="min-w-0 flex-1">
        <Show when={props.event.acronym}>
          <span class="block truncate text-xs text-muted-foreground">
            {props.event.acronym}
          </span>
        </Show>
        <span class="block truncate text-sm font-medium">
          {props.event.full_name}
        </span>
      </span>
      <ChevronRight class="size-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5" />
    </Link>
  );
}

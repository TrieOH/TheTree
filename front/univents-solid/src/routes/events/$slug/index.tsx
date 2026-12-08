import { Button } from "@trieoh/ui-solid";
import { EventDescription } from "@/features/events/ui/EventDescription";
import { selectPublicEdition, editionSearch } from "@/features/editions/model/public-edition";
import { createFileRoute, Link } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import { Show, untrack } from "solid-js";
import type { JSX } from "@solidjs/web";
import ShareIcon from "~icons/lucide/share-2";
import ArrowRightIcon from "~icons/lucide/arrow-right";
import ArrowLeftIcon from "~icons/lucide/arrow-left";
import { publicEventBySlugQueryOptions } from "@/features/events/api";
import type { EventI } from "@/features/events/model";
import { ContactSection } from "@/features/events/ui/ContactSection";
import { allPublicEditionsQueryOptions } from "@/features/editions/api";
import type { EditionI } from "@/features/editions/model";
import { EditionSummaryCard } from "@/features/editions/ui/EditionSummaryCard";
import { EventCatalog } from "@/features/events/ui/EventCatalog";
import { EventCart } from "@/features/products/ui/EventCart";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";
import { handleShare } from "@/shared/lib/share";
import { PageNotice } from "@/shared/ui/PageNotice";
import { QueryBoundary } from "@/shared/ui/QueryBoundary";
import { resolveStorageUrl } from "@/shared/lib/storage-url";

const Share = ShareIcon as unknown as () => JSX.Element;
const ArrowLeft = ArrowLeftIcon as unknown as (props: { class?: string }) => JSX.Element;
const ArrowRight = ArrowRightIcon as unknown as (props: { class?: string }) => JSX.Element;

export const Route = createFileRoute("/events/$slug/")({
  staticData: { publicFooter: true },
  loader: ({ params }) =>
    warmQuery(appQueryClient, publicEventBySlugQueryOptions(params.slug)),
  head: ({ params }) => ({
    meta: [{ title: `${params.slug} - Univents` }],
  }),
  validateSearch: editionSearch,
  component: EventPage,
});

function EventPage() {
  const params = Route.useParams();
  const search = Route.useSearch();
  const eventQuery = useQuery(() => publicEventBySlugQueryOptions(params().slug));

  return (
    <QueryBoundary
      query={eventQuery}
      what="este evento"
      skeleton={<EventSkeleton />}
      notFound={<EventNotFound />}
      class="mt-24"
    >
      {(event) => (
        // Keyed: another slug on the same route is another event, not an update
        // of this one, so the page is rebuilt instead of showing stale content.
        <Show when={event()} keyed fallback={<EventNotFound />}>
          {(loaded) => (
            <Show when={{ event: loaded, edition: search().edition }} keyed>
              {(selection) => <EventContent event={selection.event} editionId={selection.edition} />}
            </Show>
          )}
        </Show>
      )}
    </QueryBoundary>
  );
}

function EventNotFound() {
  return (
    <PageNotice
      title="Evento não encontrado"
      description="Este evento não existe ou ainda não foi publicado."
    />
  );
}

/** Same banner, logo and title boxes as the loaded page, so nothing moves when it lands. */
function EventSkeleton() {
  return (
    <div class="min-h-screen pb-24">
      <div class="relative">
        <div class="h-40 w-full animate-pulse border-b border-border bg-muted sm:h-48 md:h-56" />
        <div class="absolute inset-x-0 top-full z-10 flex -translate-y-1/2 justify-center">
          <div class="size-37.5 animate-pulse rounded-full border-4 border-accent bg-muted sm:size-40" />
        </div>
      </div>
      <div class="mx-auto max-w-6xl px-4 pt-24 sm:px-6 sm:pt-28 md:px-8">
        <div class="mx-auto h-10 w-2/3 max-w-md animate-pulse rounded-md bg-muted" />
      </div>
    </div>
  );
}

function EventContent(props: { event: EventI; editionId?: string }) {
  const event = untrack(() => props.event);
  const editionsQuery = useQuery(() => allPublicEditionsQueryOptions(event.id));
  const selected = () => selectPublicEdition(editionsQuery().data ?? [], props.editionId);
  const bannerUrl = () => resolveStorageUrl(selected()?.banner_url ?? event.banner_url);
  const logoUrl = () => resolveStorageUrl(selected()?.logo_url ?? event.logo_url);

  return (
    <div class="min-h-screen bg-background pb-24">
      <div class="relative">
        <div class="relative h-40 w-full border-b border-border sm:h-48 md:h-56">
          {bannerUrl() ? (
            <img
              src={bannerUrl()}
              alt={event.full_name}
              decoding="async"
              fetchpriority="high"
              class="h-full w-full object-cover"
            />
          ) : (
            <div class="relative h-full w-full overflow-hidden bg-primary">
              <div aria-hidden="true" class="absolute -right-16 -top-36 size-96 rounded-full border-60 border-primary-foreground/5" />
              <div aria-hidden="true" class="absolute -bottom-48 left-1/3 size-96 rounded-full border border-primary-foreground/15" />
              <div aria-hidden="true" class="absolute inset-0 bg-linear-to-r from-transparent to-primary-foreground/5" />
            </div>
          )}
        </div>
        <Link
          to="/events"
          class="absolute left-4 top-4 z-10 inline-flex items-center gap-1.5 rounded-full border border-border/50 bg-background/80 py-2 pl-3 pr-4 text-sm font-medium shadow-sm backdrop-blur-sm transition-colors hover:bg-background sm:left-6 sm:top-6"
        >
          <ArrowLeft class="size-4" />
          Eventos
        </Link>
        <Button
          variant="outline"
          size="icon"
          shape="pill"
          aria-label="Compartilhar evento"
          class="absolute right-4 top-4 z-10 border-border/50 bg-background/80 shadow-sm backdrop-blur-sm hover:bg-background sm:right-6 sm:top-6"
          onClick={() => void handleShare(event.full_name)}
        >
          <Share />
        </Button>
        <div class="absolute inset-x-0 top-full z-10 flex -translate-y-1/2 justify-center">
          <div class="flex size-37.5 items-center justify-center overflow-hidden rounded-full border-4 border-accent bg-primary shadow-lg sm:size-40">
            {logoUrl() ? (
              <img
                src={logoUrl()}
                alt={event.full_name}
                class="size-full object-cover"
              />
            ) : (
              <span class="text-xl font-bold text-primary-foreground sm:text-2xl md:text-3xl">
                {event.acronym ?? event.full_name.slice(0, 2).toUpperCase()}
              </span>
            )}
          </div>
        </div>
      </div>
      <div class="mx-auto max-w-6xl bg-background px-4 pt-24 sm:px-6 sm:pt-28 md:px-8">
        <h1 class="text-center text-3xl font-semibold leading-tight tracking-tight text-foreground sm:text-4xl md:text-5xl">
          {event.full_name}
        </h1>
        <EditionDetails event={event} editionId={props.editionId} />
      </div>
    </div>
  );
}

function EditionDetails(props: { event: EventI; editionId?: string }) {
  const editionsQuery = useQuery(() => allPublicEditionsQueryOptions(props.event.id));
  return (
    <QueryBoundary
      query={editionsQuery}
      what="as edições deste evento"
      skeleton={
        <div class="mt-6 grid gap-4 md:grid-cols-2">
          <div class="h-28 animate-pulse rounded-xl bg-muted" />
          <div class="h-28 animate-pulse rounded-xl bg-muted" />
        </div>
      }
    >
      {(editions) => <EditionBody event={props.event} editions={editions()} editionId={props.editionId} />}
    </QueryBoundary>
  );
}

function EditionBody(props: { event: EventI; editions: EditionI[]; editionId?: string }) {
  const now = Date.now();
  const editions = untrack(() => props.editions);
  const sorted = [...editions].sort((a, b) =>
    a.starts_at.localeCompare(b.starts_at),
  );
  const editionId = untrack(() => props.editionId);
  const active = selectPublicEdition(sorted, editionId, now);
  const description = () => active?.description?.trim() || props.event.description?.trim();
  const otherEditions = sorted.filter((edition) => edition.id !== active?.id);
  const before = otherEditions.filter((edition) => edition.starts_at < (active?.starts_at ?? "")).reverse();
  const after = otherEditions.filter((edition) => edition.starts_at >= (active?.starts_at ?? ""));
  const editionPreview = [before[0], after[0], ...before.slice(1), ...after.slice(1)]
    .filter((edition): edition is EditionI => edition !== undefined)
    .slice(0, 2);

  if (editionId && !active) {
    return <PageNotice title="Edição não encontrada" description="Esta edição não existe ou ainda não foi publicada." />;
  }

  return (
    <>
      {active && (
        <header class="mx-auto mt-4 border-b border-border pb-8 sm:pb-10">
          <div class="text-center">
            <div class="flex flex-wrap items-center justify-center gap-x-2 gap-y-1 text-sm text-muted-foreground">
              <h2 class="font-medium">
                {/^\d{4}$/.test(active.name) ? `Edição ${active.name}` : active.name}
              </h2>
              <span aria-hidden="true" class="size-1 rounded-full bg-muted-foreground/60" />
              <p class={active.status === "active" ? "text-emerald-700 dark:text-emerald-400" : ""}>
                {active.status === "past" ? "Encerrada" : active.status === "active" ? "Em andamento" : "Em breve"}
              </p>
            </div>
            {active.tagline && <p class="mt-2 text-sm leading-relaxed text-muted-foreground">{active.tagline}</p>}
          </div>
          <p class="mx-auto mt-3 max-w-2xl px-2 text-center text-sm leading-relaxed text-muted-foreground">
            <span class="text-foreground/85">{formatDateRange(active.starts_at, active.ends_at)}</span>
            {active.location_name && (
              <>
                <span aria-hidden="true" class="mx-2 inline-block size-0.5 rounded-full bg-muted-foreground align-middle" />
                <a href="#local-do-evento" class="underline-offset-4 transition-colors hover:text-foreground hover:underline focus-visible:outline-2 focus-visible:outline-primary">{active.location_name}</a>
              </>
            )}
          </p>
          <div class="mt-2 flex justify-center">
            <Link
              to="/events/$slug/editions"
              params={{ slug: props.event.slug }}
              class="inline-flex min-h-11 items-center justify-center gap-1.5 rounded-sm px-1 text-xs font-medium text-muted-foreground transition-colors hover:text-primary hover:underline underline-offset-4 focus-visible:outline-2 focus-visible:outline-primary"
            >
              Explorar edições
              <ArrowRight class="size-3.5" />
            </Link>
          </div>
          {description() && (
            <EventDescription text={description()!} />
          )}
        </header>
      )}
      {!active && props.event.description && <EventDescription text={props.event.description} />}
      {active && (
        <EventCatalog editionId={active.id} eventSlug={props.event.slug} />
      )}
      {otherEditions.length > 0 && (
        <section class="mt-12 w-full border-t border-border pt-8">
          <div class="mb-5 flex flex-wrap items-end justify-between gap-4">
            <div>
              <p class="mb-2 text-xs font-medium uppercase tracking-[0.18em] text-muted-foreground">A história continua</p>
              <h2 class="text-2xl font-semibold tracking-tight sm:text-3xl">Outras edições</h2>
              <p class="mt-2 text-sm text-muted-foreground">Revisite um encontro ou descubra o próximo capítulo.</p>
            </div>
            <Link
              to="/events/$slug/editions"
              params={{ slug: props.event.slug }}
              class="inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-full border border-border px-4 py-2 text-sm font-semibold text-primary sm:min-h-0 sm:w-auto transition-colors hover:bg-muted focus-visible:outline-2 focus-visible:outline-primary"
            >
              Ver todas as edições ({sorted.length})
              <ArrowRight class="size-4" />
            </Link>
          </div>
          <div class="grid gap-4 md:grid-cols-2">
            {editionPreview.map((edition) => (
              <EditionSummaryCard edition={edition} eventSlug={props.event.slug} />
            ))}
          </div>
          {otherEditions.length > editionPreview.length && (
            <p class="mt-3 text-xs text-muted-foreground">
              Mostrando {editionPreview.length} de {otherEditions.length} outras edições.
            </p>
          )}
        </section>
      )}
      {active?.location_name && (
        <section id="local-do-evento" class="relative z-0 mt-8 w-full scroll-mt-6 sm:mt-10">
          <div class="mb-4">
            <h2 class="text-xl font-semibold text-foreground sm:text-2xl">
              Local do evento
            </h2>
            <p class="mt-1 text-sm text-muted-foreground">
              {active.location_name}
              {active.location_description
                ? ` — ${active.location_description}`
                : ""}
            </p>
          </div>
          <iframe
            title={`Mapa de ${active.location_name}`}
            src={`https://www.google.com/maps?q=${encodeURIComponent(
              [active.location_name, active.location_description].filter(Boolean).join(", "),
            )}&output=embed`}
            loading="lazy"
            class="h-80 w-full overflow-hidden rounded-xl border border-border shadow-sm"
          />
        </section>
      )}
      <ContactSection event={props.event} />
      {active && (
        <EventCart
          editionId={active.id}
          eventSlug={props.event.slug}
        />
      )}
    </>
  );
}

function formatDateRange(startsAt: string, endsAt: string) {
  return new Intl.DateTimeFormat("pt-BR", {
    day: "numeric",
    month: "short",
    year: "numeric",
  }).formatRange(new Date(startsAt), new Date(endsAt));
}

import { Link, createFileRoute } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import type { JSX } from "@solidjs/web";
import { For, Show, untrack } from "solid-js";
import ArrowLeftIcon from "~icons/lucide/arrow-left";
import { allPublicEditionsQueryOptions } from "@/features/editions/api";
import type { EditionI } from "@/features/editions/model";
import { EditionSummaryCard } from "@/features/editions/ui/EditionSummaryCard";
import { publicEventBySlugQueryOptions } from "@/features/events/api";
import type { EventI } from "@/features/events/model";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";
import { PageNotice } from "@/shared/ui/PageNotice";
import { QueryBoundary } from "@/shared/ui/QueryBoundary";

const ArrowLeft = ArrowLeftIcon as unknown as () => JSX.Element;

export const Route = createFileRoute("/events/$slug/editions")({
  loader: ({ params }) =>
    warmQuery(appQueryClient, publicEventBySlugQueryOptions(params.slug)),
  head: ({ params }) => ({
    meta: [{ title: `Edições ${params.slug} - Univents` }],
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
          <p class="text-sm text-muted-foreground">{event.full_name}</p>
          <h1 class="text-3xl font-semibold tracking-tight">Edições</h1>
        </>
      }
    >
      <QueryBoundary
        query={editionsQuery}
        what="as edições"
        skeleton={
          <div class="grid gap-3 md:grid-cols-2">
            <For each={[1, 2, 3, 4]}>
              {() => <div class="h-28 animate-pulse rounded-xl bg-muted" />}
            </For>
          </div>
        }
      >
        {(editions) => <EditionGroups editions={editions()} />}
      </QueryBoundary>
    </Shell>
  );
}

function EditionGroups(props: { editions: EditionI[] }) {
  const now = Date.now();
  const editions = untrack(() => props.editions);
  const byStart = (a: EditionI, b: EditionI) => a.starts_at.localeCompare(b.starts_at);
  const current = editions
    .filter((edition) => new Date(edition.ends_at).getTime() >= now)
    .sort(byStart);
  const past = editions
    .filter((edition) => new Date(edition.ends_at).getTime() < now)
    .sort((a, b) => byStart(b, a));

  if (editions.length === 0) {
    return (
      <p class="py-10 text-center text-sm text-muted-foreground">
        Este evento ainda não tem edições publicadas.
      </p>
    );
  }
  return (
    <div class="space-y-8">
      <Group title="Em andamento e próximas" editions={current} />
      <Group title="Anteriores" editions={past} />
    </div>
  );
}

function Group(props: { title: string; editions: EditionI[] }) {
  return (
    <Show when={props.editions.length > 0}>
      <section>
        <h2 class="mb-3 text-sm font-semibold text-muted-foreground">
          {props.title}
        </h2>
        <div class="grid gap-3 md:grid-cols-2">
          <For each={props.editions}>
            {(edition) => <EditionSummaryCard edition={edition} />}
          </For>
        </div>
      </section>
    </Show>
  );
}

function Shell(props: { slug?: string; title: JSX.Element; children?: JSX.Element }) {
  return (
    <div class="min-h-screen bg-background px-4 pb-24 pt-4 md:pt-6">
      <div class="mx-auto w-full max-w-3xl">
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
        <header class="mb-6 mt-3 space-y-1">{props.title}</header>
        {props.children}
      </div>
    </div>
  );
}

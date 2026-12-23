import { Link, createFileRoute, notFound } from "@tanstack/solid-router";
import { For, Show } from "solid-js";
import { findService } from "@/features/catalog/services";
import type { DocLink } from "@/features/docs/catalog";
import { formatDate } from "@/features/docs/adr";
import { serviceGuides } from "@/features/docs/guides";
import { decisionsFor, incidentsFor } from "@/features/docs/service-docs";
import { Guides } from "@/features/docs/ui/Guides";
import { DocsPage } from "@/features/docs/ui/Page";

export const Route = createFileRoute("/services/$service/docs/")({
  loader: ({ params }) => {
    const service = findService(params.service);
    if (!service) throw notFound();
    return service;
  },
  head: ({ loaderData }) => ({ meta: [{ title: `${loaderData?.name ?? ""} docs · TrieOH dev` }] }),
  component: ServiceDocsPage,
});

/** Everything written about one service: its guides, and the decisions and incidents that name it. */
function ServiceDocsPage() {
  const service = Route.useLoaderData();
  return (
    <DocsPage title={`${service().name} docs`} says={service().description}>
      <Show
        when={serviceGuides(service().id).length > 0}
        fallback={<p class="text-muted-foreground">Nobody has written guides for {service().name} yet.</p>}
      >
        <Guides sets={serviceGuides(service().id)} />
      </Show>
      <Related title="Decisions about it" docs={decisionsFor(service().id)} />
      <Related title="Incidents it was part of" docs={incidentsFor(service().id)} />
    </DocsPage>
  );
}

function Related(props: { title: string; docs: readonly DocLink[] }) {
  return (
    <Show when={props.docs.length > 0}>
      <section class="mt-10">
        <h2 class="mb-1 font-heading text-[21px] font-semibold tracking-[-0.03em]">{props.title}</h2>
        <ul class="divide-y divide-border border-b border-border">
          <For each={props.docs}>
            {(doc) => (
              <li>
                <Link to="/docs/$category/$slug" params={{ category: doc.category, slug: doc.slug }} class="flex items-baseline gap-3 py-2 hover:text-accent">
                  <span class="min-w-0 flex-1">{doc.meta.title ?? doc.slug}</span>
                  <time datetime={doc.meta.date} class="shrink-0 text-[13px] tabular-nums text-muted-foreground">
                    {formatDate(doc.meta.date)}
                  </time>
                </Link>
              </li>
            )}
          </For>
        </ul>
      </section>
    </Show>
  );
}

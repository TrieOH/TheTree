import { dynamic } from "@solidjs/web";
import { createFileRoute, notFound } from "@tanstack/solid-router";
import { Match, Show, Switch } from "solid-js";
import { formatDate, isSuperseded } from "@/features/docs/adr";
import { docsIn, findCategory, findDoc, neighboursOf, statusWord } from "@/features/docs/catalog";
import { docComponents } from "@/features/docs/components";
import { severityLabel, severityOf } from "@/features/docs/incident";
import { DecisionLinks, SupersededNotice } from "@/features/docs/ui/AdrFacts";
import { IncidentFacts } from "@/features/docs/ui/IncidentFacts";
import { Reading } from "@/features/docs/ui/Page";

export const Route = createFileRoute("/docs/$category/$slug")({
  loader: async ({ params }) => {
    const doc = findDoc(params.category, params.slug);
    if (!doc) throw notFound();
    const { default: Content } = await doc.load();
    return { meta: doc.meta, slug: doc.slug, file: doc.file, category: findCategory(params.category)!, Content, ...neighboursOf(doc) };
  },
  head: ({ loaderData }) => ({ meta: [{ title: `${loaderData?.meta.title ?? "Doc"} · TrieOH dev` }] }),
  component: DocPage,
});

function DocPage() {
  const data = Route.useLoaderData();
  // Dynamic, so moving to another doc swaps the body, not just the header.
  const Content = dynamic(() => data().Content);
  const meta = () => data().meta;
  const kind = () => data().category.id;
  const decision = () => kind() === "decisions";
  const incident = () => kind() === "incident-reports";
  const docs = () => docsIn(kind());
  const at = () => docs().findIndex((doc) => doc.slug === data().slug);
  const severity = () => severityOf(meta());
  const status = () => (isSuperseded(meta()) ? "replaced" : statusWord(meta().status) === "accepted" ? "in force" : statusWord(meta().status));
  const next = () => {
    const doc = data().next;
    if (!doc) return undefined;
    const title = doc.meta.title ?? doc.slug;
    const href = `/docs/${doc.category}/${doc.slug}`;
    if (decision()) return { label: `Before this: ${title}`, note: doc.meta.number?.replace("ADR-", "") ?? "", href };
    if (incident()) return { label: `Before this: ${title}`, note: formatDate(doc.meta.date) ?? "", href };
    return { label: `Next: ${title}`, note: `${at() + 2} of ${docs().length}`, href };
  };

  return (
    <Reading
      eyebrow={
        <Switch fallback={<>{`${data().category.label}, ${at() + 1} of ${docs().length}`}</>}>
          <Match when={decision()}>
            Decision {meta().number?.replace("ADR-", "")}, {formatDate(meta().date)}, {status()}
            <Show when={meta().updated}>, changed on {formatDate(meta().updated)}</Show>
          </Match>
          <Match when={incident()}>
            Incident, {formatDate(meta().date)}, {statusWord(meta().status)}
            <Show when={severity()}>{(level) => <>, {severityLabel(level()).toLowerCase()}</>}</Show>
          </Match>
        </Switch>
      }
      title={meta().title}
      lead={decision() ? meta().summary : undefined}
      file={data().file}
      stops={decision() || incident() ? undefined : docs().map((doc) => ({ title: doc.meta.title ?? doc.slug, href: `/docs/${kind()}/${doc.slug}` }))}
      next={next()}
    >
      <Show when={decision()}>
        <SupersededNotice meta={meta()} />
      </Show>
      <Show when={incident()}>
        <IncidentFacts meta={meta()} />
      </Show>
      <article class="prose-doc">
        <Content components={docComponents} />
      </article>
      <Show when={decision()}>
        <DecisionLinks meta={meta()} />
      </Show>
    </Reading>
  );
}

import { dynamic } from "@solidjs/web";
import { Link, createFileRoute, notFound } from "@tanstack/solid-router";
import { Show } from "solid-js";
import { findService } from "@/features/catalog/services";
import { docComponents } from "@/features/docs/components";
import { findServiceDoc, groupsOf, type ServiceDocLink } from "@/features/docs/service-docs";
import { Reading } from "@/features/docs/ui/Page";

export const Route = createFileRoute("/services/$service/docs/$slug")({
  loader: async ({ params }) => {
    const service = findService(params.service);
    const doc = service && findServiceDoc(service.id, params.slug);
    if (!service || !doc) throw notFound();
    const { default: Content } = await doc.load();
    // Read with the other pages for the same reader, in the order Guides lists them.
    const set = groupsOf(service.id, doc.audience).flatMap((group) => group.docs);
    return { service, meta: doc.meta, slug: doc.slug, file: doc.file, audience: doc.audience, set, Content };
  },
  head: ({ loaderData }) => ({
    meta: [{ title: `${loaderData?.meta.title ?? "Doc"} · ${loaderData?.service.name ?? ""} · TrieOH dev` }],
  }),
  component: ServiceDocPage,
});

const hrefOf = (doc: ServiceDocLink) => `/services/${doc.service}/docs/${doc.slug}`;

function ServiceDocPage() {
  const data = Route.useLoaderData();
  // Dynamic, so moving to another doc swaps the body, not just the header.
  const Content = dynamic(() => data().Content);
  const at = () => data().set.findIndex((doc) => doc.slug === data().slug);
  const next = () => data().set[at() + 1];
  return (
    <Reading
      eyebrow={
        <>
          <Link to="/services/$service/docs" params={{ service: data().service.id }} class="hover:text-accent">
            {data().audience === "consumer" ? `Use ${data().service.name} in an app` : `Change ${data().service.name} itself`}
          </Link>
          , {at() + 1} of {data().set.length}
          <Show when={data().meta.group}>{(group) => <>, {group()}</>}</Show>
        </>
      }
      title={data().meta.title}
      file={data().file}
      stops={data().set.map((doc) => ({ title: doc.meta.title ?? doc.slug, href: hrefOf(doc) }))}
      next={next() && { label: `Next: ${next()!.meta.title ?? next()!.slug}`, note: `${at() + 2} of ${data().set.length}`, href: hrefOf(next()!) }}
    >
      <article class="prose-doc">
        <Content components={docComponents} />
      </article>
    </Reading>
  );
}

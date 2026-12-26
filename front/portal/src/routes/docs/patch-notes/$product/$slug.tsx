import { dynamic } from "@solidjs/web";
import { createFileRoute, notFound } from "@tanstack/solid-router";
import { docComponents } from "@/features/docs/components";
import { Reading } from "@/features/docs/ui/Page";
import { NOTES, NOTE_TYPES, findNote, noteVersion, productName, releaseTarget, type NoteLink } from "@/features/patch-notes/model";
import { formatIsoDay } from "@/shared/lib/time";
import { TargetLink } from "@/shared/ui/target-link";

export const Route = createFileRoute("/docs/patch-notes/$product/$slug")({
  loader: async ({ params }) => {
    const found = findNote(params.product, params.slug);
    if (!found) throw notFound();
    const { load, ...note } = found;
    const { default: Content } = await load();
    const same = NOTES.filter((other) => other.product === note.product);
    const older = same[same.findIndex((other) => other.slug === note.slug) + 1];
    return { note: note as NoteLink, Content, older: older && { title: older.title, slug: older.slug, date: older.date } };
  },
  head: ({ loaderData }) => ({ meta: [{ title: `${loaderData?.note.title ?? "Patch note"} · TrieOH dev` }] }),
  component: PatchNotePage,
});

function PatchNotePage() {
  const data = Route.useLoaderData();
  const Content = dynamic(() => data().Content);
  const note = () => data().note;
  return (
    <Reading
      eyebrow={
        <>
          {productName(note().product)}, {formatIsoDay(note().date)} {note().date.slice(0, 4)},{" "}
          <span style={{ color: NOTE_TYPES[note().type].color }}>{NOTE_TYPES[note().type].label.toLowerCase()}</span> in{" "}
          <TargetLink target={releaseTarget(note())} class="underline decoration-border underline-offset-[3px] hover:text-accent">
            {noteVersion(note())}
          </TargetLink>
        </>
      }
      title={note().title}
      file={`docs/patch-notes/${note().product}.md`}
      next={
        data().older && {
          label: `Before this: ${data().older!.title}`,
          note: formatIsoDay(data().older!.date),
          href: `/docs/patch-notes/${note().product}/${data().older!.slug}`,
        }
      }
    >
      <article class="prose-doc">
        <Content components={docComponents} />
      </article>
    </Reading>
  );
}

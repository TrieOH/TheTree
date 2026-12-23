import { Link, createFileRoute } from "@tanstack/solid-router";
import { For, Show, createMemo } from "solid-js";
import { DatedRow, DocsPage } from "@/features/docs/ui/Page";
import {
  NOTES,
  NOTE_TYPES,
  filterNotes,
  noteVersion,
  productColor,
  productName,
  type NoteAudience,
  type NoteFilter,
  type NoteType,
} from "@/features/patch-notes/model";
import { NoteFilters } from "@/features/patch-notes/ui/NoteFilters";
import { formatIsoDay } from "@/shared/lib/time";

export const Route = createFileRoute("/docs/patch-notes/")({
  // The filter is part of the address, so a filtered list can be shared.
  validateSearch: (search: Record<string, unknown>): NoteFilter => ({
    ...(typeof search.product === "string" ? { product: search.product } : {}),
    ...(typeof search.type === "string" && search.type in NOTE_TYPES ? { type: search.type as NoteType } : {}),
    ...(search.audience === "users" || search.audience === "developers" ? { audience: search.audience as NoteAudience } : {}),
  }),
  head: () => ({ meta: [{ title: "Patch notes · TrieOH dev" }] }),
  component: PatchNotesPage,
});

function PatchNotesPage() {
  const filter = Route.useSearch();
  const navigate = Route.useNavigate();
  const shown = createMemo(() => filterNotes(NOTES, filter()), { name: "notes-shown" });
  const pick = (search: NoteFilter) => void navigate({ search, replace: true, resetScroll: false });
  return (
    <DocsPage title="Patch notes" says="What changed for the people who use each product.">
      <NoteFilters filter={filter()} onChange={pick} />
      <Show
        when={shown().length > 0}
        fallback={
          <p class="py-5 text-muted-foreground">
            No patch note matches.{" "}
            <button type="button" class="font-medium text-accent hover:underline" onClick={() => pick({})}>
              Clear the filters
            </button>
          </p>
        }
      >
        <ol class="divide-y divide-border">
          <For each={shown()}>
            {(note) => (
              <li>
                <Link to="/docs/patch-notes/$product/$slug" params={{ product: note.product, slug: note.slug }} class="group block">
                  <DatedRow
                    date={
                      <>
                        <time datetime={note.date} class="block">
                          {formatIsoDay(note.date)}
                        </time>
                        <span style={{ color: productColor(note.product) }}>{productName(note.product)}</span>
                      </>
                    }
                  >
                    <b class="mb-1 block font-heading text-[18px] font-semibold leading-snug tracking-[-0.025em] group-hover:text-accent">{note.title}</b>
                    <p class="max-w-[62ch] text-muted-foreground">{note.summary}</p>
                    <small class="mt-1.5 block text-[13px] text-muted-foreground">
                      <span style={{ color: NOTE_TYPES[note.type].color }}>{NOTE_TYPES[note.type].label}</span> in {noteVersion(note)}
                    </small>
                  </DatedRow>
                </Link>
              </li>
            )}
          </For>
        </ol>
      </Show>
    </DocsPage>
  );
}

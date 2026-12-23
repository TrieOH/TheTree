import { createFileRoute } from "@tanstack/solid-router";
import { Show } from "solid-js";
import { guideSets, unwritten } from "@/features/docs/guides";
import { Guides } from "@/features/docs/ui/Guides";
import { DocsPage } from "@/features/docs/ui/Page";

export const Route = createFileRoute("/docs/guides")({
  // `?open=identityx-consumer` opens that one.
  validateSearch: (search: Record<string, unknown>): { open?: string } => (typeof search.open === "string" ? { open: search.open } : {}),
  head: () => ({ meta: [{ title: "Guides · TrieOH dev" }] }),
  component: GuidesPage,
});

function GuidesPage() {
  const search = Route.useSearch();
  return (
    <DocsPage title="Guides" says="Pick what you want to do. The pages inside are in reading order.">
      <Guides sets={guideSets()} open={search().open} />
      <Show when={unwritten()}>{(text) => <p class="pt-5 text-muted-foreground sm:pl-7">{text()}</p>}</Show>
    </DocsPage>
  );
}

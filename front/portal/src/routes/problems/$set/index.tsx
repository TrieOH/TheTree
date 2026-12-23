import { createFileRoute, notFound } from "@tanstack/solid-router";
import { DocsPage } from "@/features/docs/ui/Page";
import { isProblemSet, problemsOf, setName } from "@/features/problems/model";
import { ProblemList } from "@/features/problems/ui/ProblemList";

export const Route = createFileRoute("/problems/$set/")({
  loader: ({ params }) => {
    if (!isProblemSet(params.set)) throw notFound();
    return params.set;
  },
  head: ({ loaderData }) => ({ meta: [{ title: `${loaderData ? setName(loaderData) : ""} errors · TrieOH dev` }] }),
  component: ProblemsPage,
});

function ProblemsPage() {
  const set = Route.useLoaderData();
  return (
    <DocsPage
      title={set() === "shared" ? "Errors every API can answer" : `${setName(set())} errors`}
      says={
        set() === "shared"
          ? `The ${problemsOf("shared").length} errors that work the same everywhere, as RFC 9457 problems.`
          : `Everything ${setName(set())} can answer beyond the shared errors, as RFC 9457 problems. Clients tell them apart by the slug at the end of type.`
      }
    >
      <ProblemList set={set()} />
    </DocsPage>
  );
}

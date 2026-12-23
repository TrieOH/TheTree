import { createFileRoute, notFound, redirect } from "@tanstack/solid-router";
import { Match, Switch } from "solid-js";
import { docsIn, findCategory } from "@/features/docs/catalog";
import { DecisionLog } from "@/features/docs/ui/DecisionLog";
import { IncidentLog } from "@/features/docs/ui/IncidentLog";
import { OnboardingPath } from "@/features/docs/ui/OnboardingPath";
import { DocsPage } from "@/features/docs/ui/Page";

export const Route = createFileRoute("/docs/$category/")({
  loader: ({ params }) => {
    const category = findCategory(params.category);
    if (!category) throw notFound();
    if (category.id === "backend" || category.id === "runbooks") {
      throw redirect({ to: "/docs/guides", search: { open: category.id }, replace: true });
    }
    return category;
  },
  head: ({ loaderData }) => ({ meta: [{ title: `${loaderData?.label ?? "Docs"} · TrieOH dev` }] }),
  component: CategoryPage,
});

const COUNT = ["no pages", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"];

function CategoryPage() {
  const category = Route.useLoaderData();
  const docs = () => docsIn(category().id);
  const count = () => COUNT[docs().length] ?? String(docs().length);

  return (
    <Switch>
      <Match when={category().id === "onboarding"}>
        <DocsPage title={`New here? Start with these ${count()}`} says={category().description}>
          <OnboardingPath docs={docs()} />
        </DocsPage>
      </Match>
      <Match when={category().id === "decisions"}>
        <DocsPage title="Why things are this way" says={`${docs().length} decisions, newest first. ${category().description}`}>
          <DecisionLog docs={docs()} />
        </DocsPage>
      </Match>
      <Match when={category().id === "incident-reports"}>
        <DocsPage title="What broke" says={category().description}>
          <IncidentLog docs={docs()} />
        </DocsPage>
      </Match>
    </Switch>
  );
}

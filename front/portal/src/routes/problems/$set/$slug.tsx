import { Link, createFileRoute, notFound } from "@tanstack/solid-router";
import { CopyButton } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import { extraDescription, findProblem, setName, statusText, type ProblemSet } from "@/features/problems/model";
import { ProblemDetails } from "@/features/problems/ui/ProblemDetails";
import { StatusPill } from "@/features/problems/ui/ProblemList";

export const Route = createFileRoute("/problems/$set/$slug")({
  loader: ({ params }) => {
    const problem = findProblem(params.set, params.slug);
    if (!problem) throw notFound();
    return { problem, set: params.set as ProblemSet };
  },
  head: ({ loaderData }) => ({ meta: [{ title: `${loaderData?.problem.slug ?? "Problem"} · TrieOH dev` }] }),
  component: ProblemPage,
});

function ProblemPage() {
  const data = Route.useLoaderData();
  const problem = () => data().problem;

  return (
    <div class="mx-auto max-w-[760px] px-4 pb-12 pt-7 sm:px-8">
      <p class="text-[13px] text-muted-foreground">
        <Link to="/problems/$set" params={{ set: data().set }} class="hover:text-accent">
          {data().set === "shared" ? "Error, every API" : `Error, ${setName(data().set)}`}
        </Link>
      </p>
      <h1 class="mb-2 mt-1 font-heading text-[28px] font-semibold leading-tight tracking-[-0.045em] sm:text-[34px]">{problem().title}</h1>
      <div class="mb-6 flex flex-wrap items-center gap-2 text-[13px] text-muted-foreground">
        <StatusPill status={problem().status} />
        <span>{statusText(problem().status)}</span>
        <code class="ml-2 font-mono text-[13px] text-foreground">{problem().slug}</code>
        <CopyButton size="sm" copiedLabel="Copied" text={() => problem().slug} label="Copy slug" />
      </div>
      <Show when={extraDescription(problem())}>
        <p class="mb-6">{extraDescription(problem())}</p>
      </Show>
      <ProblemDetails problem={problem()} />
    </div>
  );
}

import { Link } from "@tanstack/solid-router";
import { For, Match, Show, Switch, createEffect, createMemo, createSignal } from "solid-js";
import { notesFor } from "@/features/patch-notes/model";
import { Chapter } from "@/shared/charts/Chapter";
import { formatClock, formatDate, formatDurationMs } from "@/shared/lib/time";
import { LineList } from "@/shared/ui/line-list";
import { OutLink } from "@/shared/ui/out-link";
import { compareUrl, loadComparison, type Comparison } from "../../commits";
import { commitUrl, runUrl, type CiRun, type Deploy } from "../../model";
import { commitsFor, previousRelease, releaseName, runMs, runOf } from "../../shipping";
import { isFailed } from "../../stats";

const LISTED = 12;

/** One release: when, by whom, what was written about it, and its commits. */
export function ReleaseDetail(props: { deploy: Deploy; deploys: readonly Deploy[]; runs: readonly CiRun[] }) {
  const took = () => {
    const run = runOf(props.runs, props.deploy);
    return run ? runMs(run) : null;
  };
  const before = createMemo(() => previousRelease(props.deploys, props.deploy), { name: "release-before" });

  return (
    <Chapter
      title={releaseName(props.deploy)}
      say={
        <>
          <p>
            {isFailed(props.deploy) ? "Failed" : props.deploy.status === "cancelled" ? "Was cancelled" : "Went live"} on{" "}
            {formatDate(new Date(props.deploy.at))} at <b>{formatClock(new Date(props.deploy.at))}</b>, released by {props.deploy.actor}.
            <Show when={took()}>
              {(ms) => (
                <>
                  {" "}
                  It took <b>{formatDurationMs(ms())}</b>.
                </>
              )}
            </Show>
          </p>
          <p class="flex flex-wrap gap-x-4 gap-y-1">
            <OutLink href={commitUrl(props.deploy.sha)}>
              Commit <span class="font-mono text-[12.5px]">{props.deploy.sha.slice(0, 7)}</span>
            </OutLink>
            <Show when={props.deploy.runId}>{(id) => <OutLink href={runUrl(id())}>Release run</OutLink>}</Show>
          </p>
        </>
      }
    >
      <For each={notesFor(props.deploy.tag)} keyed={(note) => note.slug}>
        {(note) => (
          <article class="mb-6 rounded-lg border border-border bg-card px-4 py-3.5">
            <h3 class="font-heading text-[17px] font-semibold tracking-[-0.015em]">{note().title}</h3>
            <p class="mb-2 mt-1 text-muted-foreground">{note().summary}</p>
            <Link
              to="/docs/patch-notes/$product/$slug"
              params={{ product: note().product, slug: note().slug }}
              class="text-[13.5px] font-medium text-accent hover:underline"
            >
              Read the patch note
            </Link>
          </article>
        )}
      </For>
      <Show
        when={before()}
        fallback={<p class="text-muted-foreground">There is no older release here to compare it with, so its commits can't be listed.</p>}
      >
        {(previous) => <Commits deploy={props.deploy} from={previous().tag} />}
      </Show>
    </Chapter>
  );
}

type Answer = { state: "loading" } | { state: "failed" } | { state: "ready"; comparison: Comparison };

function Commits(props: { deploy: Deploy; from: string }) {
  const [answer, setAnswer] = createSignal<Answer>({ state: "loading" }, { name: "release-commits" });
  createEffect(
    () => [props.from, props.deploy.tag] as const,
    ([from, to]) => {
      let current = true;
      setAnswer({ state: "loading" });
      loadComparison(from, to).then(
        (comparison) => current && setAnswer({ state: "ready", comparison }),
        () => current && setAnswer({ state: "failed" }),
      );
      return () => {
        current = false;
      };
    },
  );
  const comparison = () => {
    const now = answer();
    return now.state === "ready" ? now.comparison : null;
  };
  const mine = () => commitsFor(props.deploy.component, comparison()?.commits ?? []);
  const others = () => (comparison()?.commits.length ?? 0) - Math.min(mine().length, LISTED);
  const all = (label: string) => (
    <OutLink href={compareUrl(props.from, props.deploy.tag)} class="mt-3">
      {label}
    </OutLink>
  );

  return (
    <div class="min-h-40">
      <h3 class="mb-0.5 font-heading text-[15px] font-semibold">
        {mine().length > 0 ? `${mine().length} ${mine().length === 1 ? "commit" : "commits"}` : "Commits"}
      </h3>
      <Switch>
        <Match when={answer().state === "loading"}>
          <p class="text-muted-foreground">Asking GitHub...</p>
        </Match>
        <Match when={answer().state === "failed"}>
          <p class="text-muted-foreground">GitHub didn't answer. It allows 60 questions an hour, so it may work again later.</p>
          {all("See them on GitHub")}
        </Match>
        <Match when={comparison()}>
          <Show
            when={mine().length > 0}
            fallback={<p class="text-muted-foreground">No commit changed only this product. It went out again with code it shares with the others.</p>}
          >
            <LineList
              lines={mine()
                .slice(0, LISTED)
                .map((c) => ({ href: commitUrl(c.sha), before: c.sha.slice(0, 7), text: c.text }))}
            />
          </Show>
          <Show when={others() > 0}>
            {all(`${others()} ${mine().length > 0 ? "more" : ""} ${others() === 1 ? "commit" : "commits"} in the same release, on GitHub`.replace("  ", " "))}
          </Show>
        </Match>
      </Switch>
    </div>
  );
}

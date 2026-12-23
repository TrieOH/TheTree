import { createFileRoute } from "@tanstack/solid-router";
import { Show, createMemo } from "solid-js";
import { readPullTitle } from "@/features/catalog/overview";
import { loadDelivery } from "@/features/delivery/api";
import { REPO, pullUrl, type PullRequest } from "@/features/delivery/model";
import { formatDuration, prLeadTime, timeAgo } from "@/features/delivery/stats";
import { Chapter } from "@/shared/charts/Chapter";
import { LineList } from "@/shared/ui/line-list";
import { OutLink } from "@/shared/ui/out-link";

export const Route = createFileRoute("/shipping/pulls")({
  loader: async () => (await loadDelivery()).pulls,
  head: () => ({ meta: [{ title: "Pull requests · TrieOH dev" }] }),
  component: PullsPage,
});

const MERGED = 15;

const review = (pull: PullRequest): string =>
  pull.draft ? "draft" : pull.reviewState === "approved" ? "approved" : pull.reviewState === "changes_requested" ? "changes asked" : "";

const line = (pull: PullRequest, after: string) => ({
  href: pullUrl(pull.number),
  text: readPullTitle(pull.title).text,
  after: `${after}, #${pull.number}`,
});

function PullsPage() {
  const pulls = Route.useLoaderData();
  const open = createMemo(() => pulls().filter((p) => p.state === "open"), { name: "pulls-open" });
  const merged = createMemo(
    () =>
      pulls()
        .filter((p) => p.mergedAt)
        .sort((a, b) => Date.parse(b.mergedAt!) - Date.parse(a.mergedAt!)),
    { name: "pulls-merged" },
  );
  return (
    <div class="px-4 pt-8 sm:px-8">
      <h1 class="sr-only">Pull requests</h1>
      <Chapter
        title="Waiting"
        say={
          <p>
            <b>{open().length}</b> open.
            <Show when={prLeadTime(pulls())}>
              {(ms) => (
                <>
                  {" "}
                  Half of our pull requests reach main within <b>{formatDuration(ms())}</b>.
                </>
              )}
            </Show>
          </p>
        }
      >
        <Show when={open().length > 0} fallback={<p class="text-muted-foreground">Nothing is waiting.</p>}>
          <LineList
            lines={open().map((p) => line(p, [p.author.replace("[bot]", ""), review(p), timeAgo(p.openedAt)].filter(Boolean).join(", ")))}
          />
        </Show>
      </Chapter>
      <Chapter
        title="Merged lately"
        say={
          <>
            <p>
              The newest changes in main, released or not. <b>{merged().length}</b> in the last 30 days.
            </p>
            <OutLink href={`https://github.com/${REPO}/pulls?q=is%3Apr+is%3Amerged`}>All of them</OutLink>
          </>
        }
      >
        <LineList
          lines={merged()
            .slice(0, MERGED)
            .map((p) => line(p, timeAgo(p.mergedAt!)))}
        />
      </Chapter>
    </div>
  );
}

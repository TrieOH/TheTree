import { createFileRoute } from "@tanstack/solid-router";
import { Show, createMemo, createSignal } from "solid-js";
import { loadIssues } from "@/features/issues/api";
import { PRIORITY_LABEL, isOpen, type Issue, type Priority } from "@/features/issues/model";
import { PRIORITIES, issueNotes, ownerOf, ownersIn } from "@/features/issues/stats";
import { PriorityBoard } from "@/features/issues/ui/PriorityBoard";
import { formatSpan } from "@/shared/lib/time";
import { LineList } from "@/shared/ui/line-list";
import { Pills } from "@/shared/ui/pills";

export const Route = createFileRoute("/issues/")({
  loader: () => loadIssues(),
  head: () => ({ meta: [{ title: "Open issues · TrieOH dev" }] }),
  component: OpenIssuesPage,
});

function OpenIssuesPage() {
  const data = Route.useLoaderData();
  const [owner, setOwner] = createSignal("all", { name: "issues-owner" });
  const [picked, setPicked] = createSignal<Priority | null>(null, { name: "issues-priority" });
  const open = createMemo(() => data().issues.filter(isOpen), { name: "issues-open" });
  const shown = (issue: Issue) => owner() === "all" || ownerOf(issue).id === owner();
  const filled = createMemo(() => PRIORITIES.filter((p) => open().some((issue) => issue.priority === p && shown(issue))), {
    name: "issues-filled",
  });
  // The picked one, unless this product has nothing there; then its most urgent.
  const priority = () => filled().find((p) => p === picked()) ?? filled()[0] ?? 1;
  const listed = createMemo(() => open().filter((issue) => issue.priority === priority() && shown(issue)), { name: "issues-listed" });
  const pills = () => [
    { value: "all", label: "All", count: open().length },
    ...ownersIn(open()).map(({ id, name, color }) => ({
      value: id,
      label: name,
      color,
      count: open().filter((issue) => ownerOf(issue).id === id).length,
    })),
  ];

  return (
    <div class="px-4 pb-10 pt-4 sm:px-8">
      <h1 class="sr-only">Open issues</h1>
      <Show when={open().length > 0} fallback={<p class="py-6 text-muted-foreground">No open issues.</p>}>
        <Pills label="Product" class="-mx-2.5 mb-5" items={pills()} value={owner()} onChange={setOwner} />
        <PriorityBoard issues={open()} shown={shown} priority={priority()} onPriority={setPicked} />
        <h2 class="sr-only">{PRIORITY_LABEL[priority()]}</h2>
        <LineList
          lines={listed().map((issue) => ({
            href: issue.url ?? "https://linear.app/trieoh",
            before: issue.identifier,
            dot: ownerOf(issue).color,
            text: issue.title,
            after: issueNotes(issue),
          }))}
        />
      </Show>
      <Show when={data().syncedAt}>
        {(at) => <p class="mt-6 text-[13px] text-muted-foreground">Checked against Linear {formatSpan(Date.now() - Date.parse(at()))} ago.</p>}
      </Show>
    </div>
  );
}

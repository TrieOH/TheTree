import { For, Show, createMemo, createSignal } from "solid-js";
import { PRIORITY_LABEL, type Issue, type Priority } from "@/features/issues/model";
import { Chapter, Readout } from "@/shared/charts/Chapter";

const ORDER: readonly Priority[] = [1, 2, 3, 4, 0];
const STRENGTH: Record<Priority, number> = { 1: 1, 2: 0.95, 3: 0.55, 4: 0.27, 0: 0.7 };

/** One square per open issue, brighter for a higher priority. */
export function OpenIssues(props: { color: string; issues: readonly Issue[] }) {
  const [read, setRead] = createSignal<string | null>(null, { name: "issue-read" });
  const sorted = createMemo(
    () => [...props.issues].sort((a, b) => ORDER.indexOf(a.priority) - ORDER.indexOf(b.priority)),
    { name: "issues-sorted" },
  );
  const count = (priority: Priority) => props.issues.filter((issue) => issue.priority === priority).length;
  const fill = (priority: Priority) =>
    priority === 1 ? "var(--destructive)" : priority === 0 ? "var(--svc-shared)" : props.color;

  return (
    <Chapter
      title="Open issues"
      say={
        <p>
          <b>{props.issues.length}</b> in Linear
          <Show when={count(1) > 0} fallback=", none urgent.">
            , and <b class="!text-destructive dark:!text-destructive-foreground">{count(1)} urgent</b>.
          </Show>
        </p>
      }
    >
      <ul class="grid grid-cols-9 gap-[5px] sm:grid-cols-12 lg:grid-cols-16" onPointerLeave={() => setRead(null)}>
        <For each={sorted()}>
          {(issue) => (
            <li>
              <a
                href={issue.url ?? undefined}
                target="_blank"
                rel="noopener"
                aria-label={`${issue.identifier}: ${issue.title}`}
                class="block aspect-[1.45] rounded-[4px] hover:!opacity-100 hover:ring-2 hover:ring-foreground hover:ring-offset-2 hover:ring-offset-background focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                style={{ background: fill(issue.priority), opacity: STRENGTH[issue.priority] }}
                onPointerEnter={() => setRead(`${issue.identifier}  ${issue.title}`)}
              />
            </li>
          )}
        </For>
      </ul>
      <div class="mt-3 flex flex-wrap gap-x-5 gap-y-1.5 text-[13px] text-muted-foreground">
        <For each={ORDER.filter((priority) => count(priority) > 0)}>
          {(priority) => (
            <span class="flex items-center gap-1.5">
              <i class="size-[11px] rounded-[3px]" style={{ background: fill(priority), opacity: STRENGTH[priority] }} />
              {PRIORITY_LABEL[priority]} {count(priority)}
            </span>
          )}
        </For>
      </div>
      <Readout text={read()} />
    </Chapter>
  );
}

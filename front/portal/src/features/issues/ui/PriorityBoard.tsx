import { cn } from "@trieoh/ui-solid";
import { For, createSignal } from "solid-js";
import { PRIORITY_LABEL, type Issue, type Priority } from "../model";
import { PRIORITIES, ownerOf } from "../stats";

const ROWS = 7;

/** Every open issue as a square in its product's color, grouped by priority across the page. */
export function PriorityBoard(props: {
  issues: readonly Issue[];
  shown: (issue: Issue) => boolean;
  priority: Priority;
  onPriority: (priority: Priority) => void;
}) {
  const [read, setRead] = createSignal<string | null>(null, { name: "board-read" });
  const groups = () =>
    PRIORITIES.map((priority) => ({ priority, issues: props.issues.filter((issue) => issue.priority === priority) })).filter(
      (group) => group.issues.length > 0,
    );
  const columns = (count: number) => Math.ceil(count / ROWS);
  const current = (priority: Priority) => props.priority === priority;

  return (
    <div onPointerLeave={() => setRead(null)}>
      {/* A group is as wide as its columns, so a square is the same size everywhere. */}
      <div class="flex flex-col gap-6 md:flex-row md:items-start">
        <For each={groups()} keyed={(group) => group.priority}>
          {(group) => (
            <section
              class="min-w-0 md:max-w-[calc(var(--columns)*56px)] md:[flex:var(--columns)_0_calc((var(--columns)-1)*4px)]"
              style={{ "--columns": columns(group().issues.length) }}
            >
              <button
                type="button"
                aria-pressed={current(group().priority) ? "true" : "false"}
                disabled={!group().issues.some(props.shown)}
                onClick={() => props.onPriority(group().priority)}
                class={cn(
                  "mb-2 flex items-baseline gap-2 whitespace-nowrap rounded-md text-left text-[13.5px] hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-ring md:block",
                  current(group().priority) ? "text-accent hover:text-accent" : "text-muted-foreground",
                )}
              >
                <b class={cn("block font-heading text-[25px] font-semibold leading-tight tracking-[-0.04em] tabular-nums", !current(group().priority) && "text-foreground")}>
                  {group().issues.filter(props.shown).length}
                </b>
                {group().priority === 0 ? "None" : PRIORITY_LABEL[group().priority]}
              </button>
              <ul class="grid grid-cols-[repeat(auto-fill,minmax(24px,1fr))] gap-1 md:grid-flow-col md:grid-cols-[repeat(var(--columns),minmax(0,1fr))] md:grid-rows-[repeat(7,auto)]">
                <For each={group().issues} keyed={(issue) => issue.id}>
                  {(issue) => (
                    <li>
                      <a
                        href={issue().url ?? undefined}
                        target="_blank"
                        rel="noopener"
                        aria-label={`${issue().identifier}: ${issue().title}`}
                        onPointerEnter={() => setRead(`${issue().identifier}  ${issue().title}`)}
                        onFocus={() => setRead(`${issue().identifier}  ${issue().title}`)}
                        class={cn(
                          "block aspect-square rounded-[4px] transition-opacity hover:opacity-100 hover:ring-2 hover:ring-foreground hover:ring-offset-2 hover:ring-offset-background focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring",
                          props.shown(issue()) ? "opacity-[0.82]" : "opacity-[0.13]",
                        )}
                        style={{ "background-color": ownerOf(issue()).color }}
                      />
                    </li>
                  )}
                </For>
              </ul>
            </section>
          )}
        </For>
      </div>
      <p class="mb-1 mt-4 h-5 truncate text-[13px]" aria-live="polite">
        {read() ?? (
          <span class="text-muted-foreground">
            Every square is one open issue. <span class="max-sm:hidden">Point at one to read it, click it to open it in Linear.</span>
          </span>
        )}
      </p>
    </div>
  );
}

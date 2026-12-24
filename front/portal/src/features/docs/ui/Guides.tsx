import { Link } from "@tanstack/solid-router";
import { For, Show } from "solid-js";
import ChevronIcon from "~icons/lucide/chevron-down";
import { pageCount, type GuideSet } from "../guides";

/** One thing you may want to do per row; opening it shows its pages in reading order. */
export function Guides(props: { sets: readonly GuideSet[]; open?: string }) {
  return (
    <div class="divide-y divide-border border-y border-border">
      <For each={props.sets}>
        {(set, i) => (
          <details name="guides" id={set.id} open={props.open ? props.open === set.id : i() === 0} class="group/set">
            <summary class="group flex cursor-pointer list-none items-center gap-4 px-1 py-4 focus-visible:outline-2 focus-visible:outline-ring [&::-webkit-details-marker]:hidden">
              <i class="size-2 shrink-0 rounded-full" style={{ "background-color": set.color }} />
              <span class="min-w-0 flex-1">
                <b class="block font-heading text-[18.5px] font-semibold leading-snug tracking-[-0.03em] group-hover:text-accent">{set.title}</b>
                <span class="text-muted-foreground">{set.says}</span>
              </span>
              <span class="shrink-0 text-[13px] tabular-nums text-muted-foreground max-sm:hidden">
                {pageCount(set)} {pageCount(set) === 1 ? "page" : "pages"}
              </span>
              <ChevronIcon class="size-4 shrink-0 text-muted-foreground transition-transform group-open/set:rotate-180" aria-hidden="true" />
            </summary>
            <div class="pb-5 pl-7 pr-1">
              <GuidePages set={set} />
            </div>
          </details>
        )}
      </For>
    </div>
  );
}

function GuidePages(props: { set: GuideSet }) {
  /** Numbered through the whole set, not per group. */
  const before = (group: number) => props.set.groups.slice(0, group).reduce((sum, g) => sum + g.pages.length, 0);
  return (
    <For each={props.set.groups}>
      {(group, g) => (
        <section>
          <Show when={group.name}>
            <h3 class="mb-0.5 mt-4 font-heading text-[14px] font-semibold text-accent">{group.name}</h3>
          </Show>
          <ol class="divide-y divide-[var(--grid)]">
            <For each={group.pages}>
              {(page, i) => (
                <li>
                  <Link
                    to={page.href as never}
                    class="group/page grid grid-cols-[22px_minmax(0,1fr)] items-baseline gap-x-2.5 py-2 sm:grid-cols-[22px_230px_minmax(0,1fr)]"
                  >
                    <span class="tabular-nums text-muted-foreground">{before(g()) + i() + 1}</span>
                    <b class="font-medium group-hover/page:text-accent">{page.title}</b>
                    <span class="text-[13.5px] text-muted-foreground max-sm:col-start-2">{page.summary}</span>
                  </Link>
                </li>
              )}
            </For>
          </ol>
        </section>
      )}
    </For>
  );
}

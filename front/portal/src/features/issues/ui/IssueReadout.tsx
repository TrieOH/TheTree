import { Show } from "solid-js";
import { OutLink } from "@/shared/ui/out-link";
import type { Issue } from "../model";

type Read = Pick<Issue, "identifier" | "title" | "url">;

/**
 * The issue being read on a board of squares. With a mouse it's a line under
 * the board. On a touch screen the board can be taller than the screen, so it
 * stays at the bottom of it, with a link that's easier to hit than a square.
 */
export function IssueReadout(props: { issue: Read | null; idle: string }) {
  return (
    <>
      <p class="mb-1 mt-4 h-5 truncate text-[13px] touch:h-auto touch:whitespace-normal" aria-live="polite">
        <Show when={props.issue} fallback={<span class="text-muted-foreground">{props.idle}</span>}>
          {(issue) => (
            <span class="touch:hidden">
              {issue().identifier} {issue().title}
            </span>
          )}
        </Show>
      </p>
      <Show when={props.issue}>
        {(issue) => (
          <div
            data-keep-reading
            class="fixed inset-x-3 bottom-[calc(4.75rem+env(safe-area-inset-bottom))] z-20 hidden rounded-xl border border-border bg-popover p-3.5 text-popover-foreground shadow-xl touch:block lg:bottom-4 lg:left-auto lg:w-96"
          >
            <p class="leading-snug">
              <span class="mr-2 font-mono text-[12.5px] text-muted-foreground">{issue().identifier}</span>
              {issue().title}
            </p>
            <OutLink href={issue().url ?? "https://linear.app/trieoh"} class="mt-2 py-1 text-accent">
              Open in Linear
            </OutLink>
          </div>
        )}
      </Show>
    </>
  );
}

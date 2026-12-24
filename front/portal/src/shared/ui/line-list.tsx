import type { JSX } from "@solidjs/web";
import { For } from "solid-js";

export interface Line {
  /** Where it leads, outside the portal. */
  href: string;
  /** Small, before the text. */
  before?: string;
  /** A product's color, before the text. */
  dot?: string;
  text: string;
  /** Small, at the end of the line. */
  after?: JSX.Element;
}

/** Plain rows that each open one thing: commits, pull requests. */
export function LineList(props: { lines: readonly Line[] }) {
  return (
    <ul class="divide-y divide-border border-b border-border">
      <For each={props.lines} keyed={(line) => line.href}>
        {(line) => (
          <li>
            <a href={line().href} target="_blank" rel="noopener" class="flex items-baseline gap-3 py-2 hover:text-accent">
              {line().before ? <span class="min-w-[58px] shrink-0 font-mono text-[12.5px] text-muted-foreground">{line().before}</span> : null}
              {line().dot ? <i class="size-2 shrink-0 self-center rounded-full max-sm:mt-2 max-sm:self-start" style={{ "background-color": line().dot }} /> : null}
              <span class="min-w-0 flex-1 sm:truncate">{line().text}</span>
              {line().after ? <span class="shrink-0 text-right text-[13px] tabular-nums text-muted-foreground max-sm:max-w-[42%]">{line().after}</span> : null}
            </a>
          </li>
        )}
      </For>
    </ul>
  );
}

import type { JSX } from "@solidjs/web";
import { cn } from "@trieoh/ui-solid";
import { For, Show, type Accessor } from "solid-js";
import { formatIsoDay } from "@/shared/lib/time";
import type { DayStack } from "./days";

/** What every square needs; give it a background color. */
export const SQUARE =
  "relative size-6 rounded-[4px] transition-opacity hover:opacity-100 hover:ring-2 hover:ring-foreground hover:ring-offset-2 hover:ring-offset-background focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring md:aspect-square md:size-auto md:w-[calc((100%-9px)/4)] md:rounded-[3px]";

/** The square being read, or open. */
export const CHOSEN = "ring-2 ring-foreground ring-offset-2 ring-offset-background";

/**
 * Two weeks of squares: one per thing, stacked on the day it happened. On a
 * phone each day is a row instead, newest first, so a square is big enough to
 * tap.
 */
export function DayStacks<T>(props: {
  days: readonly DayStack<T>[];
  keyOf: (item: T) => string;
  /** Said on a phone when a day has nothing. */
  empty: string;
  dimmed?: (day: string) => boolean;
  children: (item: Accessor<T>, day: Accessor<string>) => JSX.Element;
}) {
  const last = () => props.days.length - 1;
  return (
    <div class="flex flex-col-reverse md:grid md:min-h-[120px] md:auto-cols-fr md:grid-flow-col md:items-end md:gap-[9px]">
      <For each={props.days} keyed={(day) => day.day}>
        {(day, i) => (
          <div
            class={cn(
              "flex min-w-0 items-center gap-4 border-b border-border py-2 transition-opacity md:flex-col-reverse md:items-stretch md:gap-[7px] md:border-0 md:p-0",
              props.dimmed?.(day().day) && "opacity-20",
            )}
          >
            <span
              class={cn(
                "w-12 shrink-0 text-[12px] tabular-nums md:w-auto md:border-t md:border-border md:pt-1.5",
                i() === last() ? "text-foreground" : "text-muted-foreground",
              )}
            >
              <Show when={i() < last()} fallback="today">
                <span class={cn(i() > 0 && "md:hidden")}>{formatIsoDay(day().day)}</span>
                <Show when={i() > 0}>
                  <span class="max-md:hidden">{Number(day().day.slice(8))}</span>
                </Show>
              </Show>
            </span>
            <div class="flex min-w-0 flex-1 flex-wrap gap-1.5 md:flex-none md:flex-wrap-reverse md:content-start md:gap-[3px]">
              <For each={day().items} keyed={props.keyOf}>
                {(item) => <>{props.children(item, () => day().day)}</>}
              </For>
              <Show when={day().items.length === 0}>
                <span class="text-[13px] text-muted-foreground md:hidden">{props.empty}</span>
              </Show>
            </div>
          </div>
        )}
      </For>
    </div>
  );
}

/** One entry of the line under a chart that says what its colors mean. */
export function Key(props: { color: string; children: JSX.Element; mark?: JSX.Element }) {
  return (
    <li class="flex items-center gap-1.5">
      <i class="relative size-[11px] shrink-0 rounded-[3px] [--key:var(--muted-foreground)]" style={{ "background-color": props.color }}>
        {props.mark}
      </i>
      {props.children}
    </li>
  );
}

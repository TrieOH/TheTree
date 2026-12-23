import type { JSX } from "@solidjs/web";
import { Show } from "solid-js";

/**
 * What a chart says about the part being read; keeps its line so nothing
 * jumps. `point` is what to point at, `a day`. On a touch screen it
 * goes above the chart, where the hand doesn't cover it: put it in a flex
 * column with the chart.
 */
export function Readout(props: { text: string | null; idle?: string; point?: string }) {
  return (
    <p class="min-h-5 text-[13px] tabular-nums text-foreground touch:order-first touch:mb-2 touch:min-h-10" aria-live="polite">
      <Show
        when={props.text}
        fallback={
          <span class="text-muted-foreground">
            {props.idle}{" "}
            <Show when={props.point}>
              <span class="touch:hidden">Point at {props.point} to read it.</span>
              <span class="hidden touch:inline">Tap {props.point} to read it, or slide across.</span>
            </Show>
          </span>
        }
      >
        {props.text}
      </Show>
    </p>
  );
}

/** One idea per row: a heading and a sentence on the left, the chart on the right. */
export function Chapter(props: { title: string; say?: JSX.Element; children: JSX.Element }) {
  return (
    <section class="grid gap-x-9 gap-y-4 pb-11 lg:grid-cols-[210px_minmax(0,1fr)]">
      <div class="space-y-2.5 text-[14.5px] leading-normal text-muted-foreground [&_b]:font-medium [&_b]:text-foreground">
        <h2 class="font-heading text-[21px] font-semibold leading-tight tracking-[-0.035em] text-foreground">{props.title}</h2>
        {props.say}
      </div>
      <div class="min-w-0">{props.children}</div>
    </section>
  );
}

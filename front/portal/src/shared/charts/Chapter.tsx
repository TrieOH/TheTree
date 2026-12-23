import type { JSX } from "@solidjs/web";
import { Show } from "solid-js";

/** What a chart says when you point at a part of it; keeps its line so nothing jumps. */
export function Readout(props: { text: string | null; idle?: string }) {
  return (
    <p class="min-h-5 text-[13px] tabular-nums text-foreground" aria-live="polite">
      <Show when={props.text} fallback={<span class="text-muted-foreground">{props.idle}</span>}>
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

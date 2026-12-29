import type { JSX } from "@solidjs/web";
import { For, Show, type ParentProps } from "solid-js";
import { cn } from "../lib/cn";
import { shapeClass, type Shape } from "../lib/shape";

/** The card every chart sits in, so that they look alike side by side. */
export const chartSurface =
  "flex min-w-0 flex-col rounded-xl border border-border bg-card p-4 text-card-foreground";

export interface ChartPanelProps extends ParentProps {
  title: string;
  /** What the chart shows, or what is being pointed at. */
  note?: JSX.Element;
  /** At the end of the title's row. */
  action?: JSX.Element;
  shape?: Shape;
  class?: string;
}

/** A titled card for a chart or a few numbers. For a chart with its own filters use ChartCard. */
export function ChartPanel(props: ChartPanelProps) {
  return (
    <section
      aria-label={props.title}
      class={cn(chartSurface, shapeClass(props.shape, "surface"), props.class)}
    >
      <header class="flex min-w-0 items-start justify-between gap-3">
        <div class="min-w-0 flex-1">
          <h3 class="text-sm font-semibold wrap-anywhere">{props.title}</h3>
          <Show when={props.note}>
            <p class="mt-1 text-xs text-muted-foreground">{props.note}</p>
          </Show>
        </div>
        {props.action}
      </header>
      <div class="mt-4 min-w-0 flex-1">{props.children}</div>
    </section>
  );
}

export interface ChartLegendProps {
  items: readonly { label: string; color: string }[];
  class?: string;
}

/** Names the colors of a chart that has more than one series. */
export function ChartLegend(props: ChartLegendProps) {
  return (
    <ul
      class={cn(
        "flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground",
        props.class,
      )}
    >
      <For each={props.items}>
        {(item) => (
          <li class="flex items-center gap-1.5">
            <span
              aria-hidden="true"
              class="size-2 shrink-0 rounded-full"
              style={{ "background-color": item.color }}
            />
            {item.label}
          </li>
        )}
      </For>
    </ul>
  );
}

import type { JSX } from "@solidjs/web";
import { createMemo, createSignal, Show, untrack } from "solid-js";
import { cn } from "../lib/cn";
import { shapeClass, type Shape } from "../lib/shape";
import { ToggleGroup } from "../toggle-group";
import { chartSurface } from "./chart-panel";

export interface ChartDeckView {
  id: string;
  /** Short, because it is also the button that opens the chart. */
  label: string;
  /** What the chart shows, or what is being pointed at. */
  note?: JSX.Element;
  render: () => JSX.Element;
}

export interface ChartDeckProps {
  /** Names the group of charts to screen readers. */
  title: string;
  views: readonly ChartDeckView[];
  /** Controlled view, paired with onChange. The first one is shown without it. */
  value?: string;
  onChange?: (id: string) => void;
  shape?: Shape;
  class?: string;
}

/** Several charts in the place of one: a row of buttons picks which is drawn. */
export function ChartDeck(props: ChartDeckProps) {
  const [chosen, setChosen] = createSignal<string>();
  // A chart may leave the list while it is open, like one with no data left.
  const current = createMemo(
    () =>
      props.views.find((view) => view.id === (props.value ?? chosen()))?.id ??
      props.views[0]?.id,
  );
  const view = () => props.views.find((item) => item.id === current());
  return (
    <section
      aria-label={props.title}
      class={cn(chartSurface, shapeClass(props.shape, "surface"), props.class)}
    >
      <ToggleGroup
        ariaLabel={props.title}
        shape="soft"
        items={props.views.map(({ id, label }) => ({ value: id, label }))}
        value={current() ?? ""}
        onChange={(id) => {
          setChosen(id);
          props.onChange?.(id);
        }}
      />
      <Show when={view()?.note}>
        <p class="mt-2.5 text-xs text-muted-foreground">{view()?.note}</p>
      </Show>
      <div class="mt-3 min-w-0 flex-1">
        <Show when={current()} keyed>
          {(id) =>
            // What the chart reads updates it from inside.
            untrack(() => props.views.find((item) => item.id === id))?.render()
          }
        </Show>
      </div>
    </section>
  );
}

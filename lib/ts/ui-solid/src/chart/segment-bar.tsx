import { createMemo, For } from "solid-js";
import { cn } from "../lib/cn";

export interface SegmentBarItem {
  id: string;
  label: string;
  value: number;
  /** Tailwind background class. Use the same one in the legend. */
  color: string;
}

export interface SegmentBarProps {
  items: readonly SegmentBarItem[];
  valueFormatter?: (value: number) => string;
  class?: string;
}

/** One bar split into the parts of a whole. Parts with nothing take no space. */
export function SegmentBar(props: SegmentBarProps) {
  const parts = createMemo(() =>
    props.items.filter((item) => Number.isFinite(item.value) && item.value > 0),
  );
  const text = () =>
    parts()
      .map(
        (item) =>
          `${item.label}: ${props.valueFormatter?.(item.value) ?? item.value.toLocaleString("pt-BR")}`,
      )
      .join(", ");
  return (
    <div
      role="img"
      aria-label={text()}
      hidden={!parts().length}
      class={cn("flex h-2 gap-0.5", !parts().length && "hidden", props.class)}
    >
      <For each={parts()} keyed={(item) => item.id}>
        {(item) => (
          <span
            title={`${item().label}: ${props.valueFormatter?.(item().value) ?? item().value.toLocaleString("pt-BR")}`}
            class={cn(
              "min-w-1 first:rounded-l-full last:rounded-r-full",
              item().color,
            )}
            style={{ "flex-grow": item().value }}
          />
        )}
      </For>
    </div>
  );
}

import { cn } from "@trieoh/ui-solid";
import { For, Show, createEffect } from "solid-js";
import { centerIn } from "@/shared/lib/row-scroll";

export interface Pill<T extends string> {
  value: T;
  label: string;
  color?: string;
  count?: number;
}

/** One row to pick one of a few things. On a phone it scrolls sideways instead of wrapping. */
export function Pills<T extends string>(props: {
  label: string;
  items: readonly Pill<T>[];
  value: T;
  onChange: (value: T) => void;
  class?: string;
}) {
  let row: HTMLElement | undefined;
  createEffect(
    () => props.value,
    () => centerIn(row, "[aria-pressed=true]"),
  );
  return (
    <div
      ref={(element) => {
        row = element;
      }}
      role="group"
      aria-label={props.label}
      class={cn("relative flex gap-1 overflow-x-auto [scrollbar-width:none]", props.class)}
    >
      <For each={props.items} keyed={(item) => item.value}>
        {(item) => (
          <button
            type="button"
            aria-pressed={props.value === item().value ? "true" : "false"}
            onClick={() => props.onChange(item().value)}
            class={cn(
              "flex shrink-0 items-center gap-1.5 whitespace-nowrap rounded-md px-2.5 py-1.5 text-[13.5px] hover:bg-foreground/[0.07] focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring",
              props.value === item().value && "bg-foreground/[0.07]",
            )}
          >
            <Show when={item().color}>{(color) => <i class="size-2 rounded-full" style={{ "background-color": color() }} />}</Show>
            {item().label}
            <Show when={item().count !== undefined}>
              <span class="tabular-nums text-muted-foreground">{item().count}</span>
            </Show>
          </button>
        )}
      </For>
    </div>
  );
}

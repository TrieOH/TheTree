import { cn } from "@trieoh/ui-solid";
import type { ParentProps } from "solid-js";

const dots = {
  good: "bg-success",
  moving: "bg-warning",
  bad: "bg-destructive dark:bg-destructive-foreground",
  off: "bg-muted-foreground/45",
};
export type StatusTone = keyof typeof dots;

/** A colored dot next to what it means. */
export function StatusText(
  props: ParentProps<{ tone: StatusTone; class?: string }>,
) {
  return (
    <span class={cn("inline-flex items-center gap-2", props.class)}>
      <span
        aria-hidden="true"
        class={cn("size-2 shrink-0 rounded-full", dots[props.tone])}
      />
      {props.children}
    </span>
  );
}

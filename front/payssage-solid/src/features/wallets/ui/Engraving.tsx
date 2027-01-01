import { cn } from "@trieoh/ui-solid";
import { createMemo } from "solid-js";
import { engraving } from "../model/engraving";

/** Sandbox money isn't real, so its engraving comes out dashed. */
export function Engraving(props: {
  id: string;
  sandbox: boolean;
  lines?: number;
  class?: string;
}) {
  const path = createMemo(() => engraving(props.id, props.lines));
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 540 150"
      preserveAspectRatio="xMaxYMid slice"
      fill="none"
      stroke="currentColor"
      stroke-width="1"
      stroke-dasharray={props.sandbox ? "1.5 5" : undefined}
      class={cn("pointer-events-none absolute -z-10 text-accent", props.class)}
    >
      <path d={path()} vector-effect="non-scaling-stroke" />
    </svg>
  );
}

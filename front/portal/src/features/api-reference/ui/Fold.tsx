import type { JSX } from "@solidjs/web";
import { cn } from "@trieoh/ui-solid";

/**
 * Collapses anything: a one-row grid that animates its row to 0. Closed
 * content stays mounted (hidden), so opening it again is instant.
 */
export function Fold(props: { open: boolean; class?: string; id?: string; children: JSX.Element }) {
  return (
    <div
      id={props.id}
      class={cn(
        "grid transition-[grid-template-rows,opacity] duration-200 ease-out motion-reduce:transition-none",
        props.open ? "grid-rows-[1fr]" : "grid-rows-[0fr] opacity-0",
        props.class,
      )}
      inert={!props.open}
    >
      <div class={cn("min-h-0 overflow-hidden", !props.open && "invisible [transition:visibility_0s_.2s]")}>
        {props.children}
      </div>
    </div>
  );
}

import type { JSX } from "@solidjs/web";
import { cn } from "@trieoh/ui-solid";
import ExternalIcon from "~icons/lucide/arrow-up-right";

/** A quiet link that leaves the portal. */
export function OutLink(props: { href: string; class?: string; children: JSX.Element }) {
  return (
    <a
      href={props.href}
      target="_blank"
      rel="noopener"
      class={cn("inline-flex items-center gap-1 text-[13.5px] font-medium text-muted-foreground hover:text-accent", props.class)}
    >
      {props.children}
      <ExternalIcon class="size-3.5 opacity-70" aria-hidden="true" />
    </a>
  );
}

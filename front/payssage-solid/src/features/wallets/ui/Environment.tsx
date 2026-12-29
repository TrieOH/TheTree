import { Badge } from "@trieoh/ui-solid";
import { Show } from "solid-js";

/** Production is the normal state, so only sandbox stands out. */
export function Environment(props: { sandbox: boolean }) {
  return (
    <Show
      when={props.sandbox}
      fallback={
        <span class="inline-flex shrink-0 items-center gap-1.5 text-xs font-medium text-muted-foreground">
          <span class="size-1.5 rounded-full bg-success" aria-hidden="true" />
          Produção
        </span>
      }
    >
      <Badge class="border-dashed border-accent bg-accent/10 text-ink">
        Sandbox
      </Badge>
    </Show>
  );
}

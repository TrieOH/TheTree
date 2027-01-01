import { cn } from "@trieoh/ui-solid";
import { Show } from "solid-js";

/** Said when a team shows up with IDs, as its names didn't come. */
export const NamesMissing = (props: {
  team: { failed: () => boolean; retry: () => void };
  class?: string;
}) => (
  <Show when={props.team.failed()}>
    <p role="status" class={cn("text-xs text-muted-foreground", props.class)}>
      Os nomes não carregaram, então aparecem os IDs.{" "}
      <button
        type="button"
        class="cursor-pointer font-medium text-foreground underline underline-offset-2"
        onClick={() => props.team.retry()}
      >
        Tentar de novo
      </button>
    </p>
  </Show>
);

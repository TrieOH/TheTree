import { Button } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import ChevronLeft from "~icons/lucide/chevron-left";
import ChevronRight from "~icons/lucide/chevron-right";
import type { PagedQuery } from "@trieoh/front-core-solid";

/** The buttons under a list. They sit at its end, so a new page starts at its top. */
export function Pager(props: {
  pages: Omit<PagedQuery, "query" | "items">;
  label: string;
}) {
  let nav: HTMLElement | undefined;
  function turn(move: () => void) {
    move();
    nav?.parentElement?.scrollIntoView({ block: "start" });
  }
  return (
    <Show when={props.pages.page() > 1 || props.pages.hasNext()}>
      <nav
        ref={(element) => {
          nav = element;
        }}
        aria-label={props.label}
        class="mt-3 flex items-center justify-between text-sm"
      >
        <Button
          size="sm"
          variant="ghost"
          disabled={props.pages.page() === 1}
          onClick={() => turn(props.pages.previous)}
        >
          <ChevronLeft class="size-4" />
          Anterior
        </Button>
        <span class="text-muted-foreground tabular-nums" aria-live="polite">
          Página {props.pages.page()}
        </span>
        <span
          onPointerEnter={() => props.pages.warmNext()}
          onPointerDown={() => props.pages.warmNext()}
          onFocusIn={() => props.pages.warmNext()}
        >
          <Button
            size="sm"
            variant="ghost"
            disabled={!props.pages.hasNext()}
            onClick={() => turn(props.pages.next)}
          >
            Próxima
            <ChevronRight class="size-4" />
          </Button>
        </span>
      </nav>
    </Show>
  );
}

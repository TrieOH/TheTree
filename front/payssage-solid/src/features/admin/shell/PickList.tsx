import type { JSX } from "@solidjs/web";
import { cn, SearchInput } from "@trieoh/ui-solid";
import {
  createSignal,
  dynamicComponent,
  For,
  Show,
  type ParentProps,
} from "solid-js";
import { CreateRow } from "@/shared/ui/CreateRow";

const SEARCH_FROM = 7;

/** For the link of an item, around its `PickEntry`. */
export const pickLink = (open: boolean) =>
  cn(
    "relative flex min-h-14 min-w-0 items-center gap-2.5 px-4 py-2 transition-colors focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring",
    open
      ? "bg-accent/10 before:absolute before:inset-y-2.5 before:left-0 before:w-0.75 before:rounded-r-full before:bg-accent"
      : "hover:bg-foreground/3",
  );

/** An item of the list: its name, with something short under it. */
export function PickEntry(
  props: ParentProps<{
    icon: (props: { class?: string }) => JSX.Element;
    name: string;
    open: boolean;
  }>,
) {
  const Icon = dynamicComponent(() => props.icon);
  return (
    <>
      <span
        aria-hidden="true"
        class={cn(
          "grid size-7 shrink-0 place-items-center rounded-lg",
          props.open
            ? "bg-accent/15 text-ink"
            : "bg-foreground/5 text-muted-foreground",
        )}
      >
        <Icon class="size-4" />
      </span>
      <span class="grid min-w-0 flex-1 gap-0.5">
        <span
          class={cn(
            "truncate text-sm",
            props.open ? "font-semibold" : "font-medium",
          )}
          title={props.name}
        >
          {props.name}
        </span>
        <span class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
          {props.children}
        </span>
      </span>
    </>
  );
}

/** The things of a page at its side, and the one that is open next to them. */
export function PickList<T extends { id: string; name: string }>(
  props: ParentProps<{
    items: T[];
    /** Plural and lowercase, like "grupos". */
    noun: string;
    createAction?: { label: string; onClick: () => void };
    item: (item: T) => JSX.Element;
  }>,
) {
  const [query, setQuery] = createSignal("");
  const matches = () => {
    const text = query().trim().toLowerCase();
    return props.items.filter(({ id, name }) =>
      `${name} ${id}`.toLowerCase().includes(text),
    );
  };
  return (
    <div class="grid items-start gap-x-5 gap-y-6 lg:grid-cols-[17rem_minmax(0,1fr)] 2xl:grid-cols-[19rem_minmax(0,1fr)]">
      <nav
        aria-label={`Escolher entre ${props.noun}`}
        class="flex max-h-80 min-w-0 flex-col divide-y divide-border overflow-hidden rounded-xl border border-border bg-card lg:sticky lg:top-20 lg:max-h-[calc(100dvh-6.5rem)]"
      >
        <Show when={props.items.length >= SEARCH_FROM}>
          <div class="p-2">
            <SearchInput
              aria-label={`Buscar ${props.noun}`}
              placeholder={`Buscar ${props.noun}`}
              value={query()}
              onInput={(event) => setQuery(event.currentTarget.value)}
            />
          </div>
        </Show>
        <Show when={props.createAction}>
          {(action) => (
            <CreateRow
              label={action().label}
              onClick={() => action().onClick()}
            />
          )}
        </Show>
        <ul class="min-h-0 divide-y divide-border overflow-y-auto">
          <For
            each={matches()}
            fallback={
              <li class="px-4 py-6 text-center text-sm text-muted-foreground">
                Nada encontrado.
              </li>
            }
          >
            {(item) => <li>{props.item(item)}</li>}
          </For>
        </ul>
      </nav>
      <div class="min-w-0">{props.children}</div>
    </div>
  );
}

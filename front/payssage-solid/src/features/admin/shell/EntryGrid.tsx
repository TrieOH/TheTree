import { Button, PaginatedContainer } from "@trieoh/ui-solid";
import type { JSX } from "@solidjs/web";
import { createSignal, For, Show } from "solid-js";
import Plus from "~icons/lucide/plus";

const SEARCH_FROM = 6;

/** Classes for a card in the grid: what it is above, its facts below. */
export const entryCard = {
  root: "relative isolate grid min-h-29 min-w-0 grid-rows-[1fr_2.5rem] overflow-hidden rounded-xl transition-[border-color,box-shadow] duration-200 hover:border-accent/50 hover:shadow-md focus-within:border-accent/50",
  link: "min-w-0 truncate font-heading text-base leading-tight font-semibold tracking-[-0.03em] outline-none after:absolute after:inset-0 after:rounded-xl focus-visible:after:outline-2 focus-visible:after:-outline-offset-3 focus-visible:after:outline-ring",
  footer:
    "mx-4 flex items-center justify-between gap-2 border-t border-border text-xs text-muted-foreground",
};

/** The first card of a grid, which creates one more of what is in it. */
export function NewEntryCard(props: {
  title: string;
  description: string;
  onClick: () => void;
}) {
  return (
    <Button
      variant="outline"
      aria-label={props.title}
      class="group relative isolate h-auto min-h-29 min-w-0 justify-start gap-3.5 overflow-hidden rounded-xl border-dashed border-accent/50 bg-card/40 bg-radial-[circle_at_90%_50%] from-accent/14 to-transparent to-50% px-4 py-3 text-left whitespace-normal hover:border-accent hover:bg-card"
      onClick={() => props.onClick()}
    >
      <img
        src="/giro.svg"
        alt=""
        class="pointer-events-none absolute top-1/2 -right-9 -z-10 size-40 -translate-y-1/2 opacity-15 group-hover:opacity-35 motion-safe:transition-all motion-safe:duration-700 motion-safe:group-hover:rotate-[102.86deg]"
      />
      <span class="grid size-10 shrink-0 place-items-center rounded-md bg-accent text-accent-foreground">
        <Plus class="size-5" />
      </span>
      <span class="grid min-w-0 gap-0.5 pr-14">
        <span class="font-heading text-base font-semibold tracking-tight">
          {props.title}
        </span>
        <span class="text-[13px] leading-snug font-normal text-muted-foreground">
          {props.description}
        </span>
      </span>
    </Button>
  );
}

export function EntryGrid<T extends { id: string; name: string }>(props: {
  items: T[];
  /** Plural and lowercase, like "carteiras". */
  noun: string;
  leading?: JSX.Element;
  card: (item: T) => JSX.Element;
}) {
  const [query, setQuery] = createSignal("");
  return (
    <PaginatedContainer<T>
      layout="grid"
      gap="4"
      minItemWidth="17.5rem"
      maxRows={(columns) => (columns === 1 ? 6 : 3)}
      reservedGridSlots={props.leading ? 1 : 0}
      items={props.items}
      itemLabel={props.noun}
      hideSinglePage
      filterDebounceMs={0}
      filterValue={query()}
      filterFields={["name", "id"]}
      filterPlaceholder={"Buscar " + props.noun}
      onFilterChange={
        props.items.length >= SEARCH_FROM || query() ? setQuery : undefined
      }
      renderItems={(items) => (
        <>
          <Show when={!query()}>{props.leading}</Show>
          <For each={items}>{(item) => props.card(item)}</For>
        </>
      )}
      emptyState={
        <p role="status" class="py-10 text-center text-sm text-muted-foreground">
          Nada encontrado para “{query()}”.
        </p>
      }
    />
  );
}

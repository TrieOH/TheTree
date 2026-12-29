import type { JSX } from "@solidjs/web";
import { cn, Table, type TableColumn } from "@trieoh/ui-solid";
import { For, Show } from "solid-js";
import { CreateRow } from "./CreateRow";

/** For a table that fills a card, where each row may be covered by a link. */
export const listTable =
  "whitespace-nowrap [&_:is(td,th)]:first:pl-5 [&_:is(td,th)]:last:pr-5 [&_tbody_tr]:relative [&_tbody_tr:hover]:bg-foreground/3 [&_td]:h-11 [&_td]:py-1 [&_th]:h-9 [&_th]:font-medium [&_thead]:bg-foreground/3";

/**
 * A table in a card. Where it doesn't fit, each item becomes a small block: the
 * first and last columns on top, the others under them with their headers.
 */
export function ListCard<T extends { id: string }>(props: {
  items: readonly T[];
  columns: readonly TableColumn<T>[];
  caption: string;
  /** The first row, which creates one more of what is in the list. */
  createAction?: { label: string; onClick: () => void };
  /** Said in place of the items when there are none. */
  empty?: () => JSX.Element;
  /** The columns are few and short, so the table fits in less space. */
  narrow?: boolean;
  /** What is shown is about to be replaced. */
  dimmed?: boolean;
}) {
  const first = () => props.columns[0];
  const last = () => props.columns[props.columns.length - 1];
  const middle = () => props.columns.slice(1, -1);
  const nothing = () => !props.items.length && Boolean(props.empty);
  const leading = () => (
    <div class="divide-y divide-border">
      <Show when={props.createAction}>
        {(action) => (
          <CreateRow label={action().label} onClick={() => action().onClick()} />
        )}
      </Show>
      <Show when={nothing()}>
        <div
          role="status"
          class="px-4 py-8 text-center text-sm whitespace-normal text-muted-foreground"
        >
          {props.empty?.()}
        </div>
      </Show>
    </div>
  );
  return (
    <div
      aria-busy={props.dimmed ? "true" : "false"}
      class={cn(
        "@container overflow-hidden rounded-xl border border-border bg-card transition-opacity",
        props.dimmed && "opacity-55 delay-150",
      )}
    >
      <Table
        columns={props.columns}
        items={props.items}
        caption={props.caption}
        leadingRow={(props.createAction || nothing()) && leading()}
        class={cn(
          listTable,
          "[&_td[colspan]]:p-0!",
          "hidden",
          props.narrow ? "@xl:block" : "@2xl:block",
        )}
      />
      <ul
        aria-label={props.caption}
        class={cn(
          "divide-y divide-border text-sm",
          props.narrow ? "@xl:hidden" : "@2xl:hidden",
        )}
      >
        <Show when={props.createAction || nothing()}>
          <li>{leading()}</li>
        </Show>
        <For each={props.items}>
          {(item) => (
            <li class="relative space-y-1.5 px-4 py-2.5">
              <div class="flex items-center justify-between gap-3">
                <div class="min-w-0">{first().cell(item)}</div>
                <div class="shrink-0">{last().cell(item)}</div>
              </div>
              <Show when={middle().length}>
                <dl class="flex flex-wrap gap-x-4 gap-y-1 text-xs">
                  <For each={middle()}>
                    {(column) => (
                      <div class="flex min-w-0 items-baseline gap-1.5">
                        <dt class="shrink-0 text-muted-foreground">
                          {column.header}
                        </dt>
                        <dd class="min-w-0 truncate">{column.cell(item)}</dd>
                      </div>
                    )}
                  </For>
                </dl>
              </Show>
            </li>
          )}
        </For>
      </ul>
    </div>
  );
}

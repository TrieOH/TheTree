import {
  EmptyState,
  PaginatedContainer,
  type PaginatedContainerProps,
  Table,
  type TableColumn,
} from "@trieoh/ui-solid";
import { createSignal, For } from "solid-js";
import type { JSX } from "@solidjs/web";

import fingerprint from "@/features/home/fingerprint.svg?url";

export function RecordsHeader(props: { title: string; count: number }) {
  return (
    <h1 class="mr-auto flex items-center gap-3 font-heading text-[28px] leading-tight font-[610] tracking-[-0.045em] max-sm:w-full">
      {props.title}

      <span class="rounded-md border border-border bg-foreground/4 px-2 py-0.5 font-body text-xs font-medium tracking-normal text-muted-foreground tabular-nums">
        {props.count}
      </span>
    </h1>
  );
}

export function Records<T>(props: {
  title: string;
  data: T[];
  columns: TableColumn<T>[];
  filterFields: PaginatedContainerProps<T>["filterFields"];
  sortFields: PaginatedContainerProps<T>["sortFields"];
  filterKey?: string;
  actions?: JSX.Element;
  empty?: string;
  emptyTitle?: string;
  tableClass?: string;
  grid?: {
    leading: () => JSX.Element;
    card: (item: T) => JSX.Element;
  };
  hideHeading?: boolean;
}) {
  const [query, setQuery] = createSignal("");

  const searchable = () => props.data.length > 0 || !!props.filterKey;
  return (
    <section>
      <PaginatedContainer<T>
        items={props.data}
        renderHeading={
          props.hideHeading
            ? undefined
            : (count) => <RecordsHeader title={props.title} count={count} />
        }
        filterValue={query()}
        onFilterChange={searchable() ? setQuery : undefined}
        filterPlaceholder={"Search " + props.title.toLowerCase()}
        filterFields={props.filterFields}
        sortFields={searchable() ? props.sortFields : undefined}
        headerActions={props.actions}
        pageResetKey={props.filterKey}
        locale="en"
        pageSize={props.grid ? undefined : 10}
        layout={props.grid ? "grid" : "custom"}
        minItemWidth="17.5rem"
        gap="4"
        maxRows={(columns) => (columns === 1 ? 6 : 3)}
        reservedGridSlots={props.grid ? 1 : 0}
        itemLabel={props.title.toLowerCase()}
        renderItems={(rows) =>
          props.grid ? (
            <>
              {props.grid.leading()}
              <For keyed each={rows}>
                {props.grid.card}
              </For>
            </>
          ) : (
            <Table
              class={
                "rounded-xl border border-border bg-card/40 shadow-sm light:bg-card [&_thead]:bg-foreground/3 [&_thead]:text-[13px] [&_th]:h-10.5 [&_th]:font-[530] [&_td]:h-15 [&_td]:text-sm [&_:is(td,th)]:px-3.5 [&_tbody_tr:hover]:bg-foreground/3 max-[681px]:[&_:is(td,th)]:px-2 max-[681px]:[&_:is(td,th)]:text-xs " +
                (props.tableClass ?? "")
              }
              caption={props.title}
              items={rows}
              columns={props.columns}
            />
          )
        }
        emptyState={
          props.grid && !searchable() ? (
            <div class="grid grid-cols-[repeat(auto-fill,minmax(min(100%,17.5rem),1fr))] gap-4">
              {props.grid.leading()}
            </div>
          ) : (
            <div
              role="status"
              class="relative isolate overflow-hidden rounded-xl border border-border bg-card"
            >
              <img
                src={fingerprint}
                alt=""
                class="pointer-events-none absolute -right-14 -z-10 w-80 rotate-12 opacity-20 sm:right-2 sm:opacity-40"
              />
              <EmptyState
                variant="plain"
                glow={false}
                class="px-5 py-12 sm:py-16 [&_h3]:font-heading"
                title={
                  query().trim() || searchable()
                    ? "No results"
                    : (props.emptyTitle ??
                      "No " + props.title.toLowerCase() + " yet")
                }
                description={
                  query().trim() || searchable()
                    ? "Try another search or filter."
                    : props.empty
                }
              />
            </div>
          )
        }
      />
    </section>
  );
}
const dateFormat = new Intl.DateTimeFormat("en", {
  month: "short",
  day: "numeric",
  year: "numeric",
});
export function date(value: string) {
  return value
    ? dateFormat.format(
        new Date(value.length === 10 ? value + "T00:00:00" : value),
      )
    : "—";
}

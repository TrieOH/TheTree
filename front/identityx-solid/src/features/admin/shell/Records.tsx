import {
  EmptyState,
  PaginatedContainer,
  type PaginatedContainerProps,
  Table,
  type TableColumn,
} from "@trieoh/ui-solid";
import { createSignal, For, Show } from "solid-js";
import type { JSX } from "@solidjs/web";

import Plus from "~icons/lucide/plus";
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
  createAction?: { label: string; onClick: () => void };
  actions?: JSX.Element;
  empty?: string;
  emptyTitle?: string;
  tableClass?: string;
  grid?: {
    leading: () => JSX.Element;
    empty: (clearSearch: () => void) => JSX.Element;
    card: (item: T) => JSX.Element;
  };
  hideHeading?: boolean;
}) {
  const [query, setQuery] = createSignal("");

  const searchable = () => props.data.length > 0 || !!props.filterKey;
  const emptyTitle = () =>
    query().trim() || searchable()
      ? "No results"
      : (props.emptyTitle ?? "No " + props.title.toLowerCase() + " yet");
  const renderTable = (rows: T[]) => (
    <Table
      class={
        "rounded-xl border border-border bg-card/40 shadow-sm light:bg-card [&_thead]:bg-foreground/3 [&_thead]:text-[13px] [&_th]:h-10.5 [&_th]:font-[530] [&_td]:h-15 [&_td:not([colspan])]:py-1.5 [&_td:not([colspan])]:text-sm [&_:is(td:not([colspan]),th)]:px-3.5 [&_tbody_tr:hover]:bg-foreground/3 max-[681px]:[&_:is(td:not([colspan]),th)]:px-2 max-[681px]:[&_:is(td:not([colspan]),th)]:text-xs " +
        (props.tableClass ?? "")
      }
      caption={props.title}
      leadingRow={
        props.createAction ? (
          <>
            <button
              type="button"
              onClick={() => props.createAction?.onClick()}
              class="group flex h-full min-h-14 w-full cursor-pointer items-center gap-2.5 px-2 text-left text-sm font-medium text-accent transition-colors hover:bg-accent/5 max-[681px]:text-xs focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent min-[682px]:px-3.5"
            >
              <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-accent/10 transition-colors group-hover:bg-accent/15">
                <Plus aria-hidden="true" class="size-4" />
              </span>
              {props.createAction.label}
            </button>
            <Show when={!rows.length && (query().trim() || searchable())}>
              <div
                role="status"
                class="border-t border-border px-4 py-6 text-center text-sm text-muted-foreground"
              >
                {emptyTitle()}
              </div>
            </Show>
          </>
        ) : undefined
      }
      items={rows}
      columns={props.columns}
    />
  );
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
        filterDebounceMs={props.grid ? 0 : undefined}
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
                {(item) => <>{props.grid!.card(item)}</>}
              </For>
            </>
          ) : (
            renderTable(rows)
          )
        }
        emptyState={
          props.grid ? (
            props.grid.empty(() => setQuery(""))
          ) : props.createAction ? (
            renderTable([])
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
                title={emptyTitle()}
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

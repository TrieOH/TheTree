import {
  PaginatedContainer,
  type PaginatedContainerProps,
  type SortState,
  type TableColumn,
} from "@trieoh/ui-solid";
import type { JSX } from "@solidjs/web";
import { createMemo, createSignal, untrack } from "solid-js";
import { ChoiceFilter } from "./ChoiceFilter";
import { ListCard } from "./ListCard";

/** A whole list in one table, to search, filter by status, sort and page through. */
export function RecordList<T extends { id: string }, S extends string>(props: {
  items: T[];
  columns: readonly TableColumn<T>[];
  /** Plural and lowercase, like "chaves". */
  noun: string;
  /** What the rows are, where one item may take more than one. */
  rowNoun?: string;
  /** Said in the search field, if not "Buscar" and what is in the list. */
  placeholder?: string;
  /** What is chosen in the filter, if not the status. */
  filterLabel?: string;
  /** The option of the filter that shows all. */
  everyStatus?: string;
  /** Each status with its name. */
  statuses: Readonly<Record<S, string>>;
  statusOf: (item: T) => S;
  /** The one being shown, or nothing for all. */
  status?: S;
  onStatusChange: (status?: S) => void;
  filterFields: PaginatedContainerProps<T>["filterFields"];
  sortFields: PaginatedContainerProps<T>["sortFields"];
  defaultSort: SortState<T>;
  createAction?: { label: string; onClick: () => void };
  dimmed?: boolean;
  /** Shown when nothing matches what is in the search field. */
  empty?: (text: string) => JSX.Element;
}) {
  const [search, setSearch] = createSignal("");
  const [sort, setSort] = createSignal(untrack(() => props.defaultSort));
  const shown = createMemo(() =>
    props.status
      ? props.items.filter((item) => props.statusOf(item) === props.status)
      : props.items,
  );
  const list = (items: readonly T[]) => (
    <ListCard
      items={items}
      columns={props.columns}
      caption={props.noun.charAt(0).toUpperCase() + props.noun.slice(1)}
      createAction={props.createAction}
      empty={() =>
        props.empty?.(search()) ??
        "Nada encontrado. Tente outra busca ou outro status."
      }
      dimmed={props.dimmed}
    />
  );
  return (
    <PaginatedContainer<T>
      layout="custom"
      pageSize={10}
      itemLabel={props.rowNoun ?? props.noun}
      items={shown()}
      pageResetKey={props.status}
      filterValue={search()}
      onFilterChange={setSearch}
      filterFields={props.filterFields}
      filterPlaceholder={props.placeholder ?? "Buscar " + props.noun}
      headerActions={
        <ChoiceFilter
          class="w-44 max-sm:flex-1"
          label={props.filterLabel ?? "Status"}
          all={props.everyStatus ?? "Todos os status"}
          names={props.statuses}
          value={props.status}
          onChange={props.onStatusChange}
        />
      }
      sort={sort()}
      onSortChange={setSort}
      sortFields={props.sortFields}
      renderItems={(items) => list(items)}
      emptyState={list([])}
    />
  );
}

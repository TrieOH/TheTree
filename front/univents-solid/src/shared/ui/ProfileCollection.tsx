import SearchX from "~icons/lucide/search-x";
import type { JSX } from "@solidjs/web";
import { Button, Combobox, EmptyState, PaginatedContainer } from "@trieoh/ui-solid";
import { createMemo, createSignal } from "solid-js";

export function ProfileCollection<T>(props: {
  items: T[];
  itemLabel: string;
  filterLabel: string;
  filters: readonly { value: string; label: string }[];
  filterBy: (item: T) => string;
  searchPlaceholder: string;
  searchFields: Array<keyof T>;
  renderItems: (items: T[]) => JSX.Element;
}) {
  const [query, setQuery] = createSignal("");
  const [filter, setFilter] = createSignal("");
  const items = createMemo(() =>
    filter()
      ? props.items.filter((item) => props.filterBy(item) === filter())
      : props.items,
  );

  return (
    <PaginatedContainer<T>
      items={items()}
      layout="custom"
      class="max-sm:[&>header]:flex-col max-sm:[&>header]:items-stretch max-sm:[&>header>div]:w-full max-sm:[&>header>div]:basis-auto"
      pageSize={6}
      itemLabel={props.itemLabel}
      filterValue={query()}
      onFilterChange={setQuery}
      filterFields={props.searchFields}
      filterPlaceholder={props.searchPlaceholder}
      headerActions={
        <Combobox
          shape="soft"
          aria-label={props.filterLabel}
          placeholder={props.filterLabel}
          value={filter()}
          options={[{ value: "", label: props.filterLabel }, ...props.filters]}
          searchable={false}
          class="w-full min-w-0 sm:min-w-44"
          onChange={setFilter}
        />
      }
      renderItems={(slice) => props.renderItems(slice)}
      emptyState={
        <EmptyState
          class="border-0 bg-transparent px-0 py-4 shadow-none sm:px-0 sm:py-6"
          icon={<SearchX class="size-6" aria-hidden="true" />}
          title="Nenhum resultado"
          description="Tente outro termo ou limpe os filtros para ver todos os registros."
          action={
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                setQuery("");
                setFilter("");
              }}
            >
              Limpar filtros
            </Button>
          }
        />
      }
    />
  );
}

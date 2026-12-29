import type { TableColumn } from "@trieoh/ui-solid";
import { EmptyState } from "@trieoh/ui-solid";
import type { JSX } from "@solidjs/web";
import { Pager } from "@/features/admin/shell/Pager";
import { QueryState } from "@/features/admin/shell/QueryState";
import type { usePagedQuery } from "@/shared/lib/paged-query";
import { shortId } from "@/shared/lib/text";
import { ListCard } from "@/shared/ui/ListCard";
import { rowCover } from "@/shared/ui/row-cover";
import { plainAmount } from "../model/refunds";

/** Opens the details of what is in the row, from anywhere in it. */
export const OpenRow = (props: { id: string; onClick: () => void }) => (
  <button
    type="button"
    title={props.id}
    class={`cursor-pointer font-mono ${rowCover}`}
    onClick={() => props.onClick()}
  >
    {shortId(props.id)}
  </button>
);

export const amountColumn: TableColumn<{ amount_cents: number }> = {
  id: "amount",
  header: "Valor",
  align: "right",
  cell: (item) => (
    <span class="font-semibold tabular-nums">
      {plainAmount(item.amount_cents)}
    </span>
  ),
};

/** What refunds and disputes have in common: a table read page by page. */
export function MoneyBackList<T extends { id: string }>(props: {
  list: ReturnType<typeof usePagedQuery<T>>;
  columns: readonly TableColumn<T>[];
  /** Plural and lowercase, like "devoluções". */
  noun: string;
  /** For when there is nothing to list. */
  icon: JSX.Element;
  emptyTitle: string;
  emptyHint: string;
}) {
  return (
    <>
      <QueryState
        query={props.list.query()}
        noun={`as ${props.noun}`}
        empty={!props.list.items().length}
        emptyState={
          <EmptyState
            glow={false}
            icon={props.icon}
            title={props.emptyTitle}
            description={props.emptyHint}
          />
        }
      >
        <ListCard
          items={props.list.items()}
          columns={props.columns}
          caption={`${props.noun.charAt(0).toUpperCase()}${props.noun.slice(1)} da carteira`}
          dimmed={props.list.turning()}
        />
      </QueryState>
      <Pager pages={props.list} label={`Páginas de ${props.noun}`} />
    </>
  );
}

import { Button, cn, Combobox } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import type { Wallet } from "@trieoh/payssage-api/schemas";
import X from "~icons/lucide/x";
import { ChoiceFilter } from "@/shared/ui/ChoiceFilter";
import type { Scope, TransactionSearch } from "../model/search";
import { methods } from "../model/transactions";
import { filterClass, PartyFilters } from "./PartyFilters";
import { PeriodFilter } from "./PeriodFilter";

const sides = [
  { value: "real", label: "Pagamentos reais" },
  { value: "test", label: "Pagamentos de teste" },
];

/** One row for the whole page: the charts and the list answer to it together. */
export function TransactionFilters(props: {
  /** Sellers and groups are of one wallet, so without it they can't be chosen. */
  wallet?: Wallet;
  /** Which side is shown, where the wallets are not all on the same one. */
  sandbox?: boolean;
  scope: Scope;
  onChange: (search: TransactionSearch) => void;
  /** Set while there is something to clear. */
  onReset?: () => void;
}) {
  return (
    <div
      role="group"
      aria-label="Filtros"
      class="mb-4 flex flex-wrap items-center gap-2"
    >
      <PeriodFilter period={props.scope.period} onChange={props.onChange} />
      {/* They wrap together, so none of them ends up alone in a row. */}
      <div class="grid min-w-0 grow grid-cols-2 gap-2 max-sm:w-full sm:flex">
        <ChoiceFilter
          class={filterClass(props.scope.params.method)}
          label="Método"
          all="Todos os métodos"
          names={methods}
          value={props.scope.params.method}
          onChange={(method) => props.onChange({ method })}
        />
        <Show when={props.wallet} keyed>
          {(wallet) => (
            <PartyFilters
              wallet={wallet}
              seller={props.scope.params.seller_id}
              group={props.scope.params.group_id}
              onChange={props.onChange}
            />
          )}
        </Show>
        <Show when={props.sandbox !== undefined}>
          <Combobox
            class={cn(
              filterClass(props.sandbox ? "test" : undefined),
              "sm:w-52",
            )}
            searchable={false}
            aria-label="Pagamentos reais ou de teste"
            placeholder="Pagamentos reais"
            options={sides}
            value={props.sandbox ? "test" : "real"}
            onChange={(side) => props.onChange({ test: side === "test" })}
          />
        </Show>
        <Button
          variant="ghost"
          class={cn(
            "gap-1.5 px-2 text-muted-foreground",
            // Its place is kept, so nothing moves when it shows up.
            !props.onReset && "invisible max-sm:hidden",
          )}
          onClick={() => props.onReset?.()}
        >
          <X class="size-4" />
          Limpar
        </Button>
      </div>
    </div>
  );
}

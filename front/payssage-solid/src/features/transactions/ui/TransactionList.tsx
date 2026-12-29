import type {
  Intent,
  IntentStatus,
  Wallet,
} from "@trieoh/payssage-api/schemas";
import {
  Button,
  cn,
  DebouncedSearchInput,
  PaginatedContainer,
} from "@trieoh/ui-solid";
import { createMemo, Show, untrack } from "solid-js";
import { Pager } from "@/features/admin/shell/Pager";
import { QueryState } from "@/features/admin/shell/QueryState";
import type { PaymentSource } from "@/features/transactions/model/search";
import { ChoiceFilter } from "@/shared/ui/ChoiceFilter";
import { REPORT_LIMIT, useTransactions } from "../api";
import { useOrderSearch } from "../api/useOrderSearch";
import { matchPayments, type Scope } from "../model/search";
import { statuses } from "../model/transactions";
import { ExportButton } from "./ExportButton";
import { TransactionTable } from "./TransactionTable";

const emptyBox =
  "rounded-xl border border-dashed border-border px-4 py-10 text-center text-sm text-muted-foreground";

/**
 * The API lists payments one page at a time and can't look for part of an order,
 * so a search goes through the ones that the charts already brought.
 */
export function TransactionList(props: {
  source: PaymentSource;
  /** What it goes through: the one chosen, or all of them. */
  wallets: readonly Wallet[];
  scope: Scope;
  loaded: Intent[];
  /** Older ones of the period are not in `loaded`. */
  cut: boolean;
  text: string;
  onText: (text?: string) => void;
  onStatus: (status?: IntentStatus) => void;
}) {
  const list = useTransactions(
    untrack(() => props.source),
    () => props.scope,
  );
  const order = useOrderSearch();
  const text = () => props.text.trim();
  const found = createMemo(() =>
    text() ? matchPayments(props.loaded, text(), props.scope.status) : [],
  );
  /** Only said where there is more than one. */
  const every = () => (props.source.every ? props.wallets : undefined);
  const findAnywhere = () =>
    void order.find(
      props.wallets.map((wallet) => wallet.id),
      text(),
    );
  return (
    <section
      id="lista"
      class="scroll-mt-16 pt-4"
      aria-label="Lista de transações"
    >
      <div class="mb-4 flex flex-wrap items-center gap-2">
        <form
          role="search"
          class="min-w-0 shrink grow-999 basis-48"
          onSubmit={(event) => {
            event.preventDefault();
            if (text() && !found().length) findAnywhere();
          }}
        >
          <DebouncedSearchInput
            aria-label="Buscar por pedido ou ID"
            placeholder="Buscar pedido ou ID"
            delayMs={200}
            value={props.text}
            onValueChange={(value) => props.onText(value || undefined)}
          />
        </form>
        <div class="flex grow items-center gap-2 sm:ml-auto sm:grow-0">
          <ChoiceFilter
            class="max-sm:flex-1 sm:w-48"
            label="Status"
            all="Todos os status"
            names={statuses}
            value={props.scope.status}
            onChange={props.onStatus}
          />
          {/* The API makes the file of one wallet at a time. */}
          <Show when={!props.source.every && props.wallets[0]} keyed>
            {(wallet) => <ExportButton wallet={wallet} scope={props.scope} />}
          </Show>
        </div>
      </div>
      <Show
        when={!text()}
        fallback={
          <>
            <PaginatedContainer<Intent>
              layout="custom"
              pageSize={15}
              itemLabel="transações"
              items={found()}
              pageResetKey={`${props.scope.status} ${text()}`}
              renderItems={(items) => (
                <TransactionTable items={items} wallets={every()} />
              )}
              emptyState={
                <div role="status" class={emptyBox}>
                  <p class="font-medium text-foreground">
                    Nada com “{text()}” no período e nos filtros escolhidos.
                  </p>
                  <p class="mt-1">
                    Para achar um pedido de qualquer data, digite o ID completo.
                  </p>
                  <Button
                    size="sm"
                    variant="outline"
                    class="mt-4"
                    disabled={order.pending()}
                    onClick={findAnywhere}
                  >
                    {order.pending()
                      ? "Buscando…"
                      : every()
                        ? "Buscar em todas as carteiras"
                        : "Buscar na carteira toda"}
                  </Button>
                </div>
              }
            />
            <Show when={props.cut && found().length}>
              <p class="mt-2 text-xs text-muted-foreground">
                A busca vê os {REPORT_LIMIT.toLocaleString("pt-BR")} pagamentos
                mais recentes do período.
              </p>
            </Show>
          </>
        }
      >
        <QueryState
          query={list.query()}
          noun="as transações"
          empty={!list.items().length}
          emptyState={
            <p role="status" class={emptyBox}>
              <Show
                when={props.scope.status}
                fallback="Nenhuma transação nesta página."
              >
                Nenhuma transação com esse status no período.
              </Show>
            </p>
          }
        >
          <div
            aria-busy={list.turning() ? "true" : "false"}
            class={cn(
              "transition-opacity",
              // A quick answer changes nothing but the rows.
              list.turning() && "opacity-55 delay-150",
            )}
          >
            <TransactionTable items={list.items()} wallets={every()} />
          </div>
        </QueryState>
        <Pager pages={list} label="Páginas de transações" />
      </Show>
    </section>
  );
}

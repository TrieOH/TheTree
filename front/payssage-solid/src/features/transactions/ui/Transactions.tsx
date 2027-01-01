import { useNavigate, useSearch } from "@tanstack/solid-router";
import type { Wallet } from "@trieoh/payssage-api/schemas";
import { Button, cn } from "@trieoh/ui-solid";
import { createMemo, createSignal, Show, untrack } from "solid-js";
import ChartNoAxes from "~icons/lucide/chart-no-axes-column";
import { QueryState } from "@/features/admin/shell/QueryState";
import type { PaymentSource } from "@/features/transactions/model/search";
import { readStored, store } from "@/shared/lib/browser-storage";
import { useChangeSearch } from "@/shared/lib/use-change-search";
import { useReportView } from "../api/useReportView";
import { noFilters, readScope } from "../model/search";
import { ReportCharts } from "./ReportCharts";
import { ReportSkeleton } from "./ReportSkeleton";
import { ReportCoverage, ReportSummary } from "./ReportSummary";
import { TransactionFilters } from "./TransactionFilters";
import { TransactionList } from "./TransactionList";
import { TransactionsEmpty } from "./TransactionsEmpty";

export function Transactions(props: {
  source: PaymentSource;
  /** What it goes through: the one chosen, or all of them. */
  wallets: readonly Wallet[];
}) {
  const source = untrack(() => props.source);
  const every = () => (source.every ? props.wallets : undefined);
  const search = useSearch({ from: "/admin/transactions" });
  const navigate = useNavigate({ from: "/admin/transactions" });
  const scope = createMemo(() => readScope(search()));
  const change = useChangeSearch(search);
  /** The same page and period, with only that one. */
  const openWallet = (id: string) => {
    const { org, period, from, to, method } = search();
    void navigate({
      to: ".",
      search: { org, wallet: id, period, from, to, method },
    });
  };
  const filtered = () => {
    const { method, seller, group, status, test, q } = search();
    return Boolean(method || seller || group || status || test || q);
  };
  const view = useReportView(source, scope);
  const [charts, setCharts] = createSignal(
    readStored("payssage.charts") !== "hidden",
  );
  function toggleCharts() {
    const next = !charts();
    setCharts(next);
    store("payssage.charts", next ? "shown" : "hidden");
  }
  return (
    <>
      <TransactionFilters
        wallet={source.every ? undefined : props.wallets[0]}
        sandbox={
          new Set(every()?.map((wallet) => wallet.sandbox)).size > 1
            ? source.sandbox
            : undefined
        }
        scope={scope()}
        onChange={change}
        onReset={
          filtered() || search().period ? () => change(noFilters) : undefined
        }
      />
      <QueryState
        query={view.query()}
        noun="as transações"
        skeleton={<ReportSkeleton />}
        empty={!view.all().length}
        emptyState={
          <TransactionsEmpty
            sandbox={source.sandbox}
            every={Boolean(source.every)}
            onShowAll={
              scope().period.key === "all" && !filtered()
                ? undefined
                : () => change({ ...noFilters, period: "all" })
            }
          />
        }
      >
        <div
          aria-busy={view.query().isPlaceholderData ? "true" : "false"}
          class={cn(
            "grid gap-4 transition-opacity",
            view.query().isPlaceholderData && "opacity-55 delay-150",
          )}
        >
          <ReportCoverage view={view} />
          <ReportSummary
            sandbox={source.sandbox}
            view={view}
            action={
              <Button
                size="sm"
                variant="ghost"
                class="-my-1 -mr-2 text-muted-foreground"
                aria-expanded={charts() ? "true" : "false"}
                onClick={toggleCharts}
              >
                <ChartNoAxes class="size-4" />
                {charts() ? "Ocultar gráficos" : "Mostrar gráficos"}
              </Button>
            }
          />
          <Show when={charts()}>
            <ReportCharts
              items={view.items()}
              currency={view.currency()}
              from={view.from()}
              to={view.to()}
              wallets={every()}
              onWallet={openWallet}
              onStatus={(status) => {
                change({ status });
                document
                  .getElementById("lista")
                  ?.scrollIntoView({ block: "start" });
              }}
            />
          </Show>
        </div>
        <TransactionList
          source={source}
          wallets={props.wallets}
          scope={scope()}
          loaded={view.all()}
          cut={view.cut()}
          text={String(search().q ?? "")}
          onText={(q) => change({ q })}
          onStatus={(status) => change({ status })}
        />
      </QueryState>
    </>
  );
}

import { Link } from "@tanstack/solid-router";
import type { Wallet } from "@trieoh/payssage-api/schemas";
import { ChartPanel } from "@trieoh/ui-solid";
import ArrowRight from "~icons/lucide/arrow-right";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { QueryState } from "@/features/admin/shell/QueryState";
import { AttentionPanel } from "@/features/overview/ui/AttentionPanel";
import { FirstSteps } from "@/features/overview/ui/FirstSteps";
import { useReportView } from "../api/useReportView";
import { readScope } from "../model/search";
import { MethodShares } from "./ReportCharts";
import { ReportSkeleton } from "./ReportSkeleton";
import { ReportSummary } from "./ReportSummary";
import { unitText, VolumeChart } from "./TimeCharts";
import { TransactionTable } from "./TransactionTable";
import { TransactionsEmpty } from "./TransactionsEmpty";

export function FinancialOverview(props: { wallet: Wallet }) {
  const { search } = useConsoleWorkspace();
  const scope = readScope({});
  const view = useReportView(props.wallet, () => scope);
  const range = () => ({ from: view.from(), to: view.to() });
  return (
    <QueryState
      query={view.query()}
      noun="o resumo"
      skeleton={<ReportSkeleton />}
      empty={!view.all().length}
      emptyState={
        <FirstSteps wallet={props.wallet}>
          <TransactionsEmpty sandbox={props.wallet.sandbox} recent />
        </FirstSteps>
      }
    >
      <div class="grid gap-4 lg:grid-cols-6 lg:grid-rows-[auto_auto_1fr]">
        <div class="min-w-0 lg:col-span-6">
          <ReportSummary sandbox={props.wallet.sandbox} view={view} />
        </div>
        <AttentionPanel
          wallet={props.wallet}
          class="lg:col-span-2 lg:col-start-5"
        />
        <ChartPanel
          title="Volume aprovado"
          note={`Últimos 30 dias, ${unitText(range())}`}
          class="lg:col-span-4 lg:row-span-2 lg:row-start-2"
        >
          <VolumeChart
            items={view.items()}
            currency={view.currency()}
            {...range()}
          />
        </ChartPanel>
        <ChartPanel
          title="Pix e cartão"
          note="Parte de cada um no volume"
          class="lg:col-span-2"
        >
          <MethodShares items={view.items()} currency={view.currency()} />
        </ChartPanel>
      </div>
      <section class="mt-6">
        <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h2 class="font-heading text-lg font-semibold tracking-tight">
            Transações recentes
          </h2>
          <Link
            class="inline-flex items-center gap-1.5 text-sm font-medium text-ink hover:underline"
            to="/admin/transactions"
            search={{ ...search(), wallet: props.wallet.id }}
          >
            Ver todas <ArrowRight class="size-4" aria-hidden="true" />
          </Link>
        </div>
        <TransactionTable items={view.all().slice(0, 5)} />
      </section>
    </QueryState>
  );
}

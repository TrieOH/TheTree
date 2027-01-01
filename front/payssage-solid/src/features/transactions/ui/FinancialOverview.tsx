import { Link } from "@tanstack/solid-router";
import type { Wallet } from "@trieoh/payssage-api/schemas";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { createMemo, createSignal, For, Show } from "solid-js";
import Settings from "~icons/lucide/sliders-horizontal";
import { readStored, store } from "@/shared/lib/browser-storage";
import { DashboardEditor } from "@/features/overview/ui/DashboardEditor";
import {
  dashboard,
  blockWidth,
  serialize,
} from "@/features/overview/model/dashboard";
import { Button, ChartPanel, cn } from "@trieoh/ui-solid";
import ArrowRight from "~icons/lucide/arrow-right";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { QueryState } from "@/features/admin/shell/QueryState";
import { AttentionPanel } from "@/features/overview/ui/AttentionPanel";
import { FirstSteps } from "@/features/overview/ui/FirstSteps";
import { useReportView } from "../api/useReportView";
import { readScope } from "../model/search";
import {
  MethodShares,
  PaymentHours,
  refusalRows,
  Shares,
  statusRows,
} from "./ReportCharts";
import { ReportSkeleton } from "./ReportSkeleton";
import { ReportCurrency, ReportSummary } from "./ReportSummary";
import { OutcomeChart, unitText, VolumeChart } from "./TimeCharts";
import { TransactionTable } from "./TransactionTable";
import { TransactionsEmpty } from "./TransactionsEmpty";

export function FinancialOverview(props: { wallet: Wallet }) {
  const { auth } = useAuth();
  const storageKey = () => {
    const id = auth.profile()?.id;
    return id ? `payssage:overview:${id}:${props.wallet.id}` : undefined;
  };
  return (
    <Show when={storageKey()} keyed>
      {(key) => <Dashboard wallet={props.wallet} storageKey={key} />}
    </Show>
  );
}
function Dashboard(props: { wallet: Wallet; storageKey: string }) {
  const [layout, setLayout] = createSignal(
    dashboard(readStored(props.storageKey)),
  );
  const [editing, setEditing] = createSignal(false);
  const { search } = useConsoleWorkspace();
  const scope = readScope({});
  const view = useReportView(props.wallet, () => scope);
  const range = () => ({ from: view.from(), to: view.to() });
  const refused = createMemo(() => refusalRows(view.items()));
  const panels = {
    hours: () => (
      <ChartPanel
        class="rounded-2xl border-border/60 p-5"
        title="Horários de pico"
        note="Pagamentos criados por dia e horário"
      >
        <PaymentHours items={view.items()} />
      </ChartPanel>
    ),
    outcome: () => (
      <ChartPanel
        class="rounded-2xl border-border/60 p-5"
        title="Evolução das aprovações"
        note={`Aprovados e não pagos ${unitText(range())}`}
      >
        <OutcomeChart items={view.items()} {...range()} />
      </ChartPanel>
    ),
    refusals: () => (
      <ChartPanel
        class="rounded-2xl border-border/60 p-5"
        title="Motivos de recusa"
        note="Informados pelo provedor"
      >
        <Show
          when={refused().length}
          fallback={
            <p class="py-4 text-sm text-muted-foreground">
              Nenhuma recusa registrada no período.
            </p>
          }
        >
          <Shares items={refused()} />
        </Show>
      </ChartPanel>
    ),
    summary: () => <ReportSummary sandbox={props.wallet.sandbox} view={view} />,
    attention: () => (
      <AttentionPanel
        class="rounded-2xl border-border/60 p-5"
        wallet={props.wallet}
      />
    ),
    status: () => (
      <ChartPanel
        class="rounded-2xl border-border/60 p-5"
        title="Pagamentos por status"
        note={view.currency()}
      >
        <Shares items={statusRows(view.items())} />
      </ChartPanel>
    ),
    volume: () => (
      <ChartPanel
        class="rounded-2xl border-border/60 p-5"
        title="Volume aprovado"
        note={`Últimos 30 dias, ${unitText(range())}`}
      >
        <VolumeChart
          items={view.items()}
          currency={view.currency()}
          {...range()}
        />
      </ChartPanel>
    ),
    methods: () => (
      <ChartPanel
        class="rounded-2xl border-border/60 p-5"
        title="Pix e cartão"
        note="Participação no volume aprovado"
      >
        <MethodShares items={view.items()} currency={view.currency()} />
      </ChartPanel>
    ),
    recent: () => (
      <section>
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
    ),
  };
  return (
    <>
      <Show when={!editing()}>
        <Button
          variant="outline"
          size="sm"
          class="fixed right-5 bottom-5 z-30 bg-card/95 shadow-lg backdrop-blur"
          onClick={() => setEditing(true)}
        >
          <Settings class="size-4" />
          Personalizar
        </Button>
      </Show>
      <Show when={editing()}>
        <DashboardEditor
          initial={layout()}
          close={() => setEditing(false)}
          save={(next) => {
            store(props.storageKey, serialize(next));
            setLayout(next);
            setEditing(false);
          }}
          hasData={!!view.all().length}
          render={(id) => panels[id]()}
        />
      </Show>
      <Show when={!editing()}>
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
          <Show
            when={
              !layout().layout.includes("summary") &&
              layout().layout.some((id) =>
                [
                  "volume",
                  "methods",
                  "status",
                  "hours",
                  "outcome",
                  "refusals",
                ].includes(id),
              )
            }
          >
            <ReportCurrency view={view} />
          </Show>
          <div class="flex flex-wrap gap-4">
            <For each={layout().layout}>
              {(id) => (
                <div
                  class={cn("grid min-w-0 grow", blockWidth(id, layout().wide))}
                >
                  {panels[id]()}
                </div>
              )}
            </For>
          </div>
        </QueryState>
      </Show>
    </>
  );
}

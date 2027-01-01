import type { Totals, Wallet } from "@trieoh/payssage-api/schemas";
import { ChartPanel, Skeleton } from "@trieoh/ui-solid";
import { For, Show } from "solid-js";
import { QueryState } from "@/features/admin/shell/QueryState";
import { useReportView } from "@/features/transactions/api/useReportView";
import { readScope } from "@/features/transactions/model/search";
import { money } from "@/features/transactions/model/transactions";
import { unitText, VolumeChart } from "@/features/transactions/ui/TimeCharts";
import { countText } from "@/shared/lib/text";
import { useGroup } from "../api";

function Amount(props: { label: string; value: string; note?: string }) {
  return (
    <div class="min-w-0">
      <dt class="text-[13px] text-muted-foreground">{props.label}</dt>
      <dd class="mt-1 font-heading text-lg font-semibold tracking-tight tabular-nums">
        {props.value}
      </dd>
      <dd class="mt-0.5 text-xs text-muted-foreground">{props.note}</dd>
    </div>
  );
}
function CurrencyTotals(props: { totals: Totals }) {
  const amount = (cents: number) => money(cents, props.totals.currency);
  return (
    <dl class="grid grid-cols-2 gap-x-6 gap-y-5 rounded-xl border border-border bg-card p-5 @lg:grid-cols-3 @3xl:grid-cols-5">
      <Amount
        label="Vendas"
        value={amount(props.totals.sales_cents)}
        note={countText(props.totals.sales, "venda", "vendas")}
      />
      <Amount
        label="Doações"
        value={amount(props.totals.donations_cents)}
        note={countText(props.totals.donations, "doação", "doações")}
      />
      <Amount
        label="Devolvido"
        value={amount(props.totals.refunded_cents)}
        note="De vendas e doações"
      />
      <Amount
        label="Perdido em disputas"
        value={amount(props.totals.charged_back_cents)}
      />
      <Amount
        label="Sua taxa"
        value={amount(props.totals.fee_cents)}
        note="Sem o que voltou"
      />
    </dl>
  );
}

/** When the money of the group came in. */
function GroupVolume(props: { wallet: Wallet; id: string }) {
  const view = useReportView(props.wallet, () =>
    readScope({ group: props.id, period: "all" }),
  );
  const range = () => ({ from: view.from(), to: view.to() });
  return (
    <Show when={view.items().length}>
      <ChartPanel
        title="Volume aprovado"
        note={`Desde o primeiro pagamento, ${unitText(range())}`}
      >
        <VolumeChart
          items={view.items()}
          currency={view.currency()}
          {...range()}
        />
      </ChartPanel>
    </Show>
  );
}

export function GroupTotals(props: { wallet: Wallet; id: string }) {
  const query = useGroup(props.wallet, props.id);
  return (
    <QueryState
      query={query()}
      noun="os totais"
      skeleton={<Skeleton class="h-28 w-full rounded-xl" />}
      empty={!query().data?.totals?.length}
      emptyState={
        <p class="rounded-xl border border-dashed border-border py-8 text-center text-sm text-muted-foreground">
          Nenhum pagamento aprovado neste grupo.
        </p>
      }
    >
      <div class="@container grid gap-4">
        <For each={query().data?.totals}>
          {(totals) => <CurrencyTotals totals={totals} />}
        </For>
        <GroupVolume wallet={props.wallet} id={props.id} />
      </div>
    </QueryState>
  );
}

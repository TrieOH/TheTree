import type {
  Intent,
  IntentStatus,
  Wallet,
} from "@trieoh/payssage-api/schemas";
import { ChartDeck, DashboardBarList, Heatmap } from "@trieoh/ui-solid";
import { createMemo } from "solid-js";
import { countText } from "@/shared/lib/text";
import { keyIn } from "@/shared/lib/keys-of";
import {
  byMethod,
  byMoment,
  byRefusal,
  byStatus,
  byWallet,
  HOURS_PER_CELL,
} from "../model/report";
import {
  methods,
  money,
  refusals,
  statusDots,
  statuses,
  walletName,
} from "../model/transactions";
import {
  OutcomeChart,
  unitText,
  VolumeChart,
  type TimeProps,
} from "./TimeCharts";

const weekdays = [
  "Segunda",
  "Terça",
  "Quarta",
  "Quinta",
  "Sexta",
  "Sábado",
  "Domingo",
].map((label) => ({ label, short: label.slice(0, 3) }));
const hours = Array.from({ length: 24 / HOURS_PER_CELL }, (_, slot) => ({
  label: `${slot * HOURS_PER_CELL}h às ${(slot + 1) * HOURS_PER_CELL}h`,
  short: slot % 3 === 0 ? `${slot * HOURS_PER_CELL}h` : "",
}));
/** As tall as the list of every status, which is beside it. */
const HEIGHT = 330;
const payments = (count: number) => countText(count, "pagamento", "pagamentos");

interface Share {
  id: string;
  label: string;
  value: number;
  marker?: string;
  detail?: string;
  hint?: string;
}
/** Parts of a whole: each bar's track is that whole. */
export function Shares(props: {
  items: Share[];
  onSelect?: (id: string) => void;
  selectLabel?: string;
}) {
  const total = () =>
    Math.max(
      1,
      props.items.reduce((sum, item) => sum + item.value, 0),
    );
  return (
    <DashboardBarList
      size="sm"
      showPercentage
      items={props.items}
      total={total()}
      maxValue={total()}
      onSelect={props.onSelect}
      selectLabel={props.selectLabel}
    />
  );
}

export function statusRows(items: Intent[]) {
  return byStatus(items).map(({ status, count }) => ({
    id: status,
    label: statuses[status],
    value: count,
    marker: statusDots[status],
  }));
}

/** How much of the approved volume came from each method. */
export function MethodShares(props: { items: Intent[]; currency: string }) {
  const rows = createMemo((): Share[] =>
    byMethod(props.items).map((row) => ({
      id: row.method,
      label: methods[row.method],
      value: row.approved,
      detail: money(row.approved, props.currency),
      hint: row.closed
        ? `${row.approvedCount} de ${row.closed} aprovados (${Math.round(row.approvalRate * 100)}%)`
        : "Nenhum pagamento",
    })),
  );
  return <Shares items={rows()} />;
}

export function ReportCharts(
  props: TimeProps & {
    currency: string;
    /** Shows the payments of one status in the list. */
    onStatus: (status?: IntentStatus) => void;
    /** Set when the payments are of all of these. */
    wallets?: readonly Wallet[];
    onWallet?: (id: string) => void;
  },
) {
  const perWallet = createMemo(() =>
    byWallet(props.wallets ? props.items : []).map((row) => ({
      id: row.id,
      label: walletName(props.wallets, row.id),
      value: row.approved,
      detail: money(row.approved, props.currency),
      hint: `${row.approvedCount} de ${payments(row.count)} aprovados`,
    })),
  );

  const byState = createMemo(() => statusRows(props.items));
  const refused = createMemo(() => refusalRows(props.items));
  return (
    <div class="grid gap-4 lg:grid-cols-6">
      <ChartDeck
        title="Gráficos do período"
        class="lg:col-span-4"
        views={[
          {
            id: "volume",
            label: "Volume",
            note: `Volume aprovado ${unitText(props)}`,
            render: () => (
              <VolumeChart
                items={props.items}
                currency={props.currency}
                from={props.from}
                to={props.to}
                height={HEIGHT}
              />
            ),
          },
          {
            id: "outcome",
            label: "Aprovação",
            note: `Aprovados e não pagos ${unitText(props)}`,
            render: () => (
              <OutcomeChart
                items={props.items}
                from={props.from}
                to={props.to}
                height={HEIGHT}
              />
            ),
          },
          {
            id: "moment",
            label: "Horários",
            render: () => <PaymentHours items={props.items} />,
          },
        ]}
      />
      <ChartDeck
        title="Partes do período"
        class="lg:col-span-2"
        views={[
          ...(props.wallets
            ? [
                {
                  id: "wallet",
                  label: "Carteira",
                  note: "Parte de cada uma no volume aprovado",
                  render: () => (
                    <Shares
                      items={perWallet()}
                      selectLabel="Abrir"
                      onSelect={(id) => props.onWallet?.(id)}
                    />
                  ),
                },
              ]
            : []),
          {
            id: "status",
            label: "Status",
            note: "Escolha um para filtrar a lista",
            render: () => (
              <Shares
                items={byState()}
                selectLabel="Ver na lista"
                onSelect={(id) => props.onStatus(keyIn(statuses, id))}
              />
            ),
          },
          {
            id: "method",
            label: "Método",
            note: "Parte de cada um no volume aprovado",
            render: () => (
              <MethodShares items={props.items} currency={props.currency} />
            ),
          },
          ...(refused().length
            ? [
                {
                  id: "refusal",
                  label: "Recusas",
                  note: "Motivos que o provedor informou",
                  render: () => <Shares items={refused()} />,
                },
              ]
            : []),
        ]}
      />
    </div>
  );
}

export function refusalRows(items: Intent[]) {
  return byRefusal(items).map(({ reason, count }) => ({
    id: reason,
    label: refusals[reason],
    value: count,
  }));
}

export function PaymentHours(props: { items: Intent[] }) {
  const week = createMemo(() => byMoment(props.items));
  return (
    <Heatmap
      caption="Pagamentos criados por dia da semana e horário"
      rows={weekdays}
      columns={hours}
      values={week()}
      valueFormatter={payments}
      peakLabel="Mais movimento"
      cellHeight={36}
    />
  );
}

import type { Intent } from "@trieoh/payssage-api/schemas";
import { ChartLegend, GenericChart, type ChartDatum } from "@trieoh/ui-solid";
import { createMemo } from "solid-js";
import {
  overTime,
  unitFor,
  type Bucket,
  type BucketUnit,
} from "../model/report";
import { money } from "../model/transactions";

export interface TimeProps {
  items: Intent[];
  from: Date;
  to: Date;
  /** In pixels. */
  height?: number;
}
const units = { day: "por dia", week: "por semana", month: "por mês" };
/** "por dia", "por semana" or "por mês", whichever the charts use. */
export const unitText = ({ from, to }: Pick<TimeProps, "from" | "to">) =>
  units[unitFor(from, to)];

const HEIGHT = 270;
const day = new Intl.DateTimeFormat("pt-BR", {
  day: "2-digit",
  month: "short",
});
const month = new Intl.DateTimeFormat("pt-BR", {
  month: "short",
  year: "numeric",
});
/** Also names the days between two weeks, where a line has its ticks. */
const dateText = (date: Date) => day.format(date);
const dateTexts: Record<BucketUnit, (date: Date) => string> = {
  day: dateText,
  week: dateText,
  month: (date) => month.format(date),
};
function useBuckets(props: TimeProps) {
  const unit = createMemo(() => unitFor(props.from, props.to));
  return {
    dates: () => dateTexts[unit()],
    buckets: createMemo(() =>
      overTime(props.items, props.from, props.to, unit()),
    ),
  };
}
/** Plain functions, because the chart calls them outside what Solid tracks. */
const amountTexts = (currency: string) => ({
  value: (value: number) => money(value * 100, currency),
  details: (datum: ChartDatum) => {
    const { approvedCount, ticket, refunded } = datum.bucket as Bucket;
    return [
      { label: "Pagamentos", value: String(approvedCount) },
      { label: "Ticket médio", value: money(ticket, currency) },
      { label: "Devolvido", value: money(refunded, currency) },
    ];
  },
});

const volume = [
  { key: "approved", label: "Volume aprovado", color: "var(--accent)" },
];
export function VolumeChart(props: TimeProps & { currency: string }) {
  const { dates, buckets } = useBuckets(props);
  const texts = createMemo(() => amountTexts(props.currency));
  return (
    <GenericChart
      type="bar"
      ariaLabel={`Volume aprovado ${unitText(props)}`}
      height={props.height ?? HEIGHT}
      series={volume}
      data={buckets().map((bucket) => ({
        date: bucket.start,
        value: bucket.approved / 100,
        series: "approved",
        bucket,
      }))}
      valueFormatter={texts().value}
      dateFormatter={dates()}
      tooltipDetails={texts().details}
      emptyMessage="Nenhum pagamento no período."
    />
  );
}

const outcomes = [
  { key: "approved", label: "Aprovados", color: "var(--accent)" },
  { key: "lost", label: "Não pagos", color: "var(--muted-foreground)" },
];
const wholeText = (value: number) => value.toLocaleString("pt-BR");
/** How many payments got through, next to how many didn't. */
export function OutcomeChart(props: TimeProps) {
  const { dates, buckets } = useBuckets(props);
  return (
    <>
      <ChartLegend class="mb-2" items={outcomes} />
      <GenericChart
        type="line"
        curveStyle="straight"
        ariaLabel={`Aprovados e não pagos ${unitText(props)}`}
        height={(props.height ?? HEIGHT) - 24}
        series={outcomes}
        data={buckets().flatMap(({ start, approvedCount, closed }) => [
          { date: start, value: approvedCount, series: "approved" },
          { date: start, value: closed - approvedCount, series: "lost" },
        ])}
        valueFormatter={wholeText}
        dateFormatter={dates()}
        emptyMessage="Nenhum pagamento no período."
      />
    </>
  );
}

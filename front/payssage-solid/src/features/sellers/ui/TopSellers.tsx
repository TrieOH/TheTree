import { ChartPanel } from "@trieoh/ui-solid";
import { createMemo, For, Show } from "solid-js";
import { money } from "@/features/transactions/model/transactions";
import { Shares } from "@/features/transactions/ui/ReportCharts";
import { shortId } from "@/shared/lib/text";
import type { SellerRow } from "../model/seller";

const MOST = 6;

/** Who sold the most, one chart per currency. There is none with one seller. */
export function TopSellers(props: { rows: readonly SellerRow[] }) {
  const sales = createMemo(() =>
    props.rows.flatMap(({ report }) => (report?.sales_cents ? [report] : [])),
  );
  const currencies = createMemo(() => [
    ...new Set(sales().map((report) => report.currency)),
  ]);
  const shares = (currency: string) =>
    sales()
      .filter((report) => report.currency === currency)
      .slice(0, MOST)
      .map(({ seller_id: id, sales_cents: cents }) => ({
        id,
        label: shortId(id),
        value: cents,
        detail: money(cents, currency),
      }));
  return (
    <For each={currencies()}>
      {(currency) => (
        <Show when={shares(currency).length > 1}>
          <ChartPanel
            title={`Quem mais vendeu${currencies().length > 1 ? ` em ${currency}` : ""}`}
            note="Volume de vendas no período, antes de taxas e devoluções"
          >
            <Shares items={shares(currency)} />
          </ChartPanel>
        </Show>
      )}
    </For>
  );
}

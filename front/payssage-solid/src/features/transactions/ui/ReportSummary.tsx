import type { JSX } from "@solidjs/web";
import { ToggleGroup } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import { REPORT_LIMIT } from "../api";
import type { ReportView } from "../api/useReportView";
import { periodText } from "../model/period";
import { VolumeCard } from "./VolumeCard";

const date = new Intl.DateTimeFormat("pt-BR", { dateStyle: "short" });

/** The totals of a period, with a switch when there is more than one currency. */
export function ReportSummary(props: {
  sandbox: boolean;
  view: ReportView;
  action?: JSX.Element;
}) {
  return (
    <div class="grid gap-3">
      <ReportCurrency view={props.view} />
      <VolumeCard
        currency={props.view.currency()}
        totals={props.view.totals()}
        before={props.view.before()}
        action={props.action}
        note={
          <>
            <Show
              when={props.view.cut()}
              fallback={periodText(props.view.period())}
            >
              Resumo e gráficos com os {REPORT_LIMIT.toLocaleString("pt-BR")}{" "}
              pagamentos mais recentes, desde {date.format(props.view.from())}
            </Show>
            {props.sandbox ? ", com pagamentos de teste" : ""}. O volume
            aprovado inclui o que foi devolvido e não desconta taxas.
          </>
        }
      />
    </div>
  );
}

export function ReportCurrency(props: { view: ReportView }) {
  return (
    <Show when={props.view.currencies().length > 1}>
      <ToggleGroup
        ariaLabel="Moeda"
        items={props.view
          .currencies()
          .map((currency) => ({ value: currency, label: currency }))}
        value={props.view.currency()}
        onChange={props.view.setCurrency}
      />
    </Show>
  );
}

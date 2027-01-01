import type { JSX } from "@solidjs/web";
import { Button, ToggleGroup } from "@trieoh/ui-solid";
import { Show } from "solid-js";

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
            {props.view.cut()
              ? "Período parcial"
              : periodText(props.view.period())}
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

export function ReportCoverage(props: { view: ReportView }) {
  return (
    <Show when={props.view.query().data?.cursor}>
      <div class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-warning/40 bg-warning/5 p-3 text-sm">
        <p role="status" class="min-w-0 flex-1 basis-60">
          <Show
            when={props.view.cut()}
            fallback="Período completo. Faltam pagamentos do período anterior para comparar."
          >
            Dados parciais. Apenas os{" "}
            {props.view.all().length.toLocaleString("pt-BR")} pagamentos mais
            recentes, desde {date.format(props.view.from())}, estão incluídos.
          </Show>
          <Show when={props.view.failed()}>
            {" "}
            Não foi possível carregar mais pagamentos.
          </Show>
        </p>
        <Button
          size="sm"
          variant="outline"
          disabled={
            props.view.loading() ||
            props.view.query().isFetching ||
            props.view.query().isPlaceholderData
          }
          onClick={props.view.loadMore}
        >
          {props.view.loading()
            ? "Carregando…"
            : props.view.failed()
              ? "Tentar novamente"
              : "Carregar mais"}
        </Button>
      </div>
    </Show>
  );
}

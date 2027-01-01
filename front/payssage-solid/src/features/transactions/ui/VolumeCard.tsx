import type { JSX } from "@solidjs/web";
import {
  cn,
  MetricDelta,
  SegmentBar,
  type MetricDeltaProps,
} from "@trieoh/ui-solid";
import { For, Show } from "solid-js";
import type { Measures } from "../model/report";
import { money } from "../model/transactions";

/** Refunds came out of what was approved, so they wear the same color, striped. */
const refundStripes =
  "bg-[repeating-linear-gradient(-45deg,var(--accent)_0_2px,color-mix(in_oklab,var(--accent)_25%,transparent)_2px_5px)]";
const open = "bg-muted-foreground/35";

function Stat(props: {
  label: string;
  value: string;
  hint: string;
  delta?: MetricDeltaProps;
}) {
  return (
    <div class="min-w-0">
      <dt class="truncate text-[13px] text-muted-foreground">{props.label}</dt>
      <dd class="mt-0.5 truncate font-heading text-lg font-semibold tracking-tight tabular-nums">
        {props.value}
      </dd>
      <Show
        when={props.delta}
        fallback={
          <dd class="mt-0.5 truncate text-xs leading-relaxed text-muted-foreground">
            {props.hint}
          </dd>
        }
      >
        {(delta) => (
          <dd class="mt-0.5" title={props.hint}>
            <MetricDelta {...delta()} label="" />
          </dd>
        )}
      </Show>
    </div>
  );
}

const percent = (value: number) =>
  value.toLocaleString("pt-BR", {
    style: "percent",
    maximumFractionDigits: 1,
  });

/** What one currency brought in, how much of it was given back, and how it went. */
export function VolumeCard(props: {
  currency: string;
  totals: Measures;
  /** The same number of days right before. Left out when it isn't all known. */
  before?: Measures;
  note: JSX.Element;
  /** At the end of the note. */
  action?: JSX.Element;
}) {
  const amount = (cents: number) => money(cents, props.currency);
  const refunded = () => Math.min(props.totals.refunded, props.totals.approved);
  const delta = (read: (totals: Measures) => number) =>
    props.before && {
      value: read(props.totals),
      previousValue: read(props.before),
    };
  return (
    <section
      aria-label="Resumo financeiro"
      class="@container rounded-2xl border border-border/60 bg-card bg-linear-to-br from-accent/5 via-transparent to-transparent p-5"
    >
      <div class="grid items-center gap-x-8 gap-y-5 @3xl:grid-cols-[minmax(0,5fr)_minmax(0,7fr)]">
        <div class="min-w-0">
          <dl>
            <div>
              <dt class="text-[13px] text-muted-foreground">Volume aprovado</dt>
              <dd class="mt-1 flex flex-wrap items-baseline gap-x-3 gap-y-1">
                <span class="font-heading text-3xl leading-none font-semibold tracking-[-0.04em] tabular-nums">
                  {amount(props.totals.approved)}
                </span>
                <Show when={delta((totals) => totals.approved)}>
                  {(change) => <MetricDelta {...change()} label="" />}
                </Show>
              </dd>
            </div>
          </dl>
          <SegmentBar
            class="mt-3"
            valueFormatter={amount}
            items={[
              {
                id: "kept",
                label: "Aprovado e não devolvido",
                value: props.totals.approved - refunded(),
                color: "bg-accent",
              },
              {
                id: "refunded",
                label: "Devolvido",
                value: refunded(),
                color: refundStripes,
              },
              {
                id: "open",
                label: "Em aberto",
                value: props.totals.open,
                color: open,
              },
            ]}
          />
          <dl class="mt-2 flex flex-wrap gap-x-5 gap-y-1 text-xs">
            <For
              each={[
                {
                  label: "Devolvido",
                  value: amount(props.totals.refunded),
                  color: refundStripes,
                },
                {
                  label: "Em aberto",
                  value: amount(props.totals.open),
                  color: open,
                },
              ]}
              keyed={(part) => part.label}
            >
              {(part) => (
                <div class="flex items-center gap-1.5">
                  <dt class="flex items-center gap-1.5 text-muted-foreground">
                    <span
                      aria-hidden="true"
                      class={cn("size-2 shrink-0 rounded-xs", part().color)}
                    />
                    {part().label}
                  </dt>
                  <dd class="font-medium tabular-nums">{part().value}</dd>
                </div>
              )}
            </For>
          </dl>
        </div>
        <dl class="grid grid-cols-2 gap-4 @xl:grid-cols-4">
          <Stat
            label="Aprovados"
            value={props.totals.approvedCount.toLocaleString("pt-BR")}
            hint={`De ${props.totals.count.toLocaleString("pt-BR")} criados`}
            delta={delta((totals) => totals.approvedCount)}
          />
          <Stat
            label="Taxa de aprovação"
            value={
              props.totals.closed ? percent(props.totals.approvalRate) : "—"
            }
            hint="Dos encerrados"
            delta={delta((totals) => totals.approvalRate)}
          />
          <Stat
            label="Ticket médio"
            value={
              props.totals.approvedCount ? amount(props.totals.ticket) : "—"
            }
            hint="Por aprovado"
            delta={delta((totals) => totals.ticket)}
          />
          <Stat
            label="Sua taxa"
            value={amount(props.totals.fee)}
            hint="Sem devoluções"
            delta={delta((totals) => totals.fee)}
          />
        </dl>
      </div>
      <div class="mt-4 flex flex-wrap items-center justify-between border-t border-border/50 pt-3 gap-x-4 gap-y-2">
        <p class="min-w-0 flex-1 basis-60 text-xs leading-relaxed text-muted-foreground">
          {props.note}
          <Show when={props.before}>
            {" "}
            As setas comparam com o período anterior.
          </Show>
        </p>
        {props.action}
      </div>
    </section>
  );
}

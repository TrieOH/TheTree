import { For, Show, createMemo } from "solid-js";
import { cn } from "@trieoh/ui-solid";
import { USAGE_PROJECTED_SHARE, cyclePace, projectedShare } from "../attention";
import { formatPercent, formatUsage } from "../format";
import { PLAN, type MetricsPayload, type Usage } from "../model";
import { formatDate } from "@/shared/lib/time";

/** What each guard does at its cut-off. */
const GUARD: Partial<Record<Usage["resource"], (stop: string) => string>> = {
  containers_memory: (stop) => `Containers stop at ${stop}, so we don't pay extra.`,
  ci_minutes: (stop) => `At ${stop}, releases move to GitHub's own machines.`,
};

/** Below this, a resource gets a line instead of a gauge. */
const SMALL = 0.05;

export function PlanUsage(props: { usage: readonly Usage[]; cycle: MetricsPayload["cycle"] }) {
  const rows = createMemo(
    () =>
      props.usage
        .map((usage) => {
          const cycle = usage.cycle ?? props.cycle;
          const share = usage.used / usage.included;
          const projected = projectedShare(usage, cyclePace(cycle));
          const limit = usage.stopsAt ? usage.stopsAt / usage.included : 1;
          return { usage, share, projected, limit, ends: cycle.end, tight: (projected ?? share) > Math.min(USAGE_PROJECTED_SHARE, limit) };
        })
        .sort((a, b) => b.share - a.share),
    { name: "usage-rows" },
  );
  const big = () => rows().filter((r) => r.share >= SMALL || r.tight || r.usage.stopsAt);
  const small = () => rows().filter((r) => !big().includes(r));
  const tight = () => rows().filter((r) => r.tight);
  const label = (usage: Usage) => PLAN[usage.resource].label;
  const amount = (usage: Usage, value: number) => formatUsage(value, PLAN[usage.resource].unit);

  return (
    <>
      <p class="mb-8 mt-1 text-muted-foreground">
        How much of what we already pay for is used.{" "}
        <Show when={tight().length > 0} fallback="Nothing is close to its limit.">
          <span class="text-warn">Close to the limit: {tight().map((r) => label(r.usage)).join(", ")}.</span>
        </Show>
      </p>
      <div class="grid gap-x-11 gap-y-9 md:grid-cols-2">
        <For each={big()}>
          {(row) => (
            <section>
              <div class="mb-3 flex items-baseline justify-between gap-3">
                <h2 class="font-heading text-[19px] font-semibold tracking-[-0.03em]">{label(row.usage)}</h2>
                <p class="text-muted-foreground">
                  <b class="font-heading text-[24px] font-semibold tracking-[-0.04em] tabular-nums text-foreground">{formatPercent(row.share, 0)}</b> used
                </p>
              </div>
              <div class="relative h-3.5 rounded-full bg-muted" role="img" aria-label={`${label(row.usage)}: ${formatPercent(row.share, 0)} used`}>
                <Show when={row.projected}>
                  {(projected) => (
                    <i
                      class={cn("absolute inset-y-0 left-0 rounded-full opacity-35", row.tight ? "bg-warn" : "bg-ok")}
                      style={{ width: `${Math.min(1, projected()) * 100}%` }}
                    />
                  )}
                </Show>
                <i
                  class={cn("absolute inset-y-0 left-0 rounded-full", row.tight ? "bg-warn" : "bg-ok")}
                  style={{ width: `${Math.min(1, row.share) * 100}%` }}
                />
                <Show when={row.usage.stopsAt}>
                  <i class="absolute -inset-y-1.5 w-0.5 rounded-full bg-destructive dark:bg-destructive-foreground" style={{ left: `${row.limit * 100}%` }} />
                </Show>
              </div>
              <p class="mt-3.5 text-[14px] text-muted-foreground">
                <span class="tabular-nums text-foreground">{amount(row.usage, row.usage.used)}</span> of {amount(row.usage, row.usage.included)}.{" "}
                <Show when={row.projected}>
                  {(projected) => (
                    <>
                      At this pace it reaches <span class="text-foreground">{formatPercent(projected(), 0)}</span> by {formatDate(new Date(row.ends))}.{" "}
                    </>
                  )}
                </Show>
                {row.usage.stopsAt ? GUARD[row.usage.resource]?.(amount(row.usage, row.usage.stopsAt)) : null}
              </p>
            </section>
          )}
        </For>
      </div>
      <Show when={small().length > 0}>
        <h2 class="mb-1.5 mt-10 font-heading text-[19px] font-semibold tracking-[-0.03em]">Barely used</h2>
        <ul class="divide-y divide-border border-b border-border">
          <For each={small()}>
            {(row) => (
              <li class="grid grid-cols-[1fr_auto] items-center gap-x-5 gap-y-1.5 py-2.5 md:grid-cols-[230px_1fr_190px_88px]">
                <span>{label(row.usage)}</span>
                <span class="h-1.5 overflow-hidden rounded-full bg-muted max-md:order-3 max-md:col-span-2">
                  <i class="block h-full min-w-[3px] rounded-full bg-ok" style={{ width: `${row.share * 100}%` }} />
                </span>
                <span class="text-right text-[13px] tabular-nums text-muted-foreground max-md:hidden">
                  {amount(row.usage, row.usage.used)} of {amount(row.usage, row.usage.included)}
                </span>
                <span class="whitespace-nowrap text-right font-medium tabular-nums">{row.share < 0.001 ? "under 0.1%" : formatPercent(row.share, 1)}</span>
              </li>
            )}
          </For>
        </ul>
      </Show>
    </>
  );
}

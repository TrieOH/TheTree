import { Meter, type MeterMarker } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import { cyclePace, projectedShare } from "../attention";
import { PLAN, type PlanResource, type Usage } from "../model";
import { formatCount, formatPercent, formatUsage } from "../format";

/** What each guard does at its cut-off: the red tick's label and the note under the bar. */
const GUARDS: Partial<Record<PlanResource, { marker: string; note: (stop: number) => string }>> = {
  containers_memory: {
    marker: "The container guard stops containers here",
    note: (stop) => `the container guard stops every API container at ${stop.toFixed(1)} GiB-h`,
  },
  ci_minutes: {
    marker: "Releases move to GitHub's runners here",
    note: (stop) => `releases move to GitHub's runners at ${formatCount(stop)} min`,
  },
};

/**
 * Used against included. The tick is where usage lands by the end of the cycle
 * if it keeps its pace so far; the red tick is where its guard steps in. `pace`
 * is the Workers cycle's; a usage with its own cycle uses that instead.
 */
export function UsageBar(props: { usage: Usage; pace: number }) {
  const plan = () => PLAN[props.usage.resource];
  const guard = () => GUARDS[props.usage.resource];
  const pace = () => (props.usage.cycle ? cyclePace(props.usage.cycle) : props.pace);
  const share = () => props.usage.used / props.usage.included;
  const projected = () => projectedShare(props.usage, pace());
  const limit = () => (props.usage.stopsAt ? props.usage.stopsAt / props.usage.included : 1);
  const tight = () => (projected() ?? share()) > Math.min(0.8, limit());
  const markers = (): MeterMarker[] => [
    ...(projected() !== null && projected()! <= 1
      ? [{ value: projected()!, label: "Where usage lands by the end of the cycle at this pace" }]
      : []),
    ...(props.usage.stopsAt && guard()
      ? [{ value: limit(), label: guard()!.marker, tone: "destructive" as const }]
      : []),
  ];
  return (
    <div class="space-y-1.5">
      <Meter
        value={share()}
        label={plan().label}
        valueLabel={
          <>
            <span class="text-foreground">{formatPercent(share(), share() < 0.1 ? 1 : 0)}</span> now
            <Show when={projected() !== null}>
              , <span class={tight() ? "text-warn" : "text-foreground"}>{formatPercent(projected(), 0)}</span> by the
              end
            </Show>
          </>
        }
        tone={tight() ? "warning" : "success"}
        markers={markers()}
      />
      <p class="text-[12px] text-muted-foreground">
        {formatUsage(props.usage.used, plan().unit)} of {formatUsage(props.usage.included, plan().unit)} included
        <Show when={props.usage.stopsAt && guard()}>
          <>; {guard()!.note(props.usage.stopsAt!)}</>
        </Show>
        .
      </p>
    </div>
  );
}

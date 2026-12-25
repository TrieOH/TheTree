import { cn } from "@trieoh/ui-solid";
import { For } from "solid-js";
import { Chapter, Readout } from "@/shared/charts/Chapter";
import { createReader } from "@/shared/charts/reader";
import { formatDurationMs } from "@/shared/lib/time";
import type { Timeline, TimelineStep } from "../../shipping";

const PHASE_COLOR: Record<string, string> = {
  runner: "var(--svc-shared)",
  parse: "var(--svc-shared)",
  checks: "var(--svc-univents)",
  publish: "var(--svc-identityx)",
};

/** The release as it happens: each step starts where the one before it ends. */
export function Steps(props: { timeline: Timeline }) {
  const reader = createReader("steps-read");
  const says = (step: TimelineStep) => `${step.name}: usually ${formatDurationMs(step.medianMs)}, up to ${formatDurationMs(step.p90Ms)} in slow runs`;
  const share = (ms: number) => `${(ms / Math.max(1, props.timeline.totalMs)) * 100}%`;
  return (
    <Chapter
      title="Step by step"
      say={
        <p>
          What happens, in order, and how long each step usually takes. Steps under 3 seconds are left out. Together they take{" "}
          {formatDurationMs(props.timeline.hiddenMs)}.
        </p>
      }
    >
      <div class="flex flex-col">
        <div ref={reader.ref}>
        <For each={props.timeline.phases} keyed={(phase) => phase.job}>
          {(phase) => (
            <section class="mb-3.5" style={{ "--phase": PHASE_COLOR[phase().job] }}>
              <h3 class="mb-1 text-[13px] font-semibold text-[color:var(--phase)]">{phase().name}</h3>
              <ol>
                <For each={phase().steps}>
                  {(step) => (
                    <li
                      data-part={says(step)}
                      class={cn(
                        "-mx-1.5 grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 rounded-md px-1.5 py-[3px] text-[13px] sm:grid-cols-[180px_minmax(0,1fr)_74px]",
                        reader.part() === says(step) && "bg-[var(--reading)]",
                      )}
                    >
                      <span class="truncate">{step.name}</span>
                      <span class="relative h-[9px] rounded-full bg-foreground/[0.06] max-sm:order-3 max-sm:col-span-2 max-sm:mb-1.5 max-sm:h-1.5">
                        <i
                          class="absolute inset-y-0 min-w-[3px] rounded-full bg-[var(--phase)]"
                          style={{ left: share(step.startMs), width: share(step.medianMs) }}
                        />
                      </span>
                      <span class="text-right tabular-nums text-muted-foreground">{formatDurationMs(step.medianMs)}</span>
                    </li>
                  )}
                </For>
              </ol>
            </section>
          )}
        </For>
        </div>
        <Readout text={reader.part()} point="a step" />
      </div>
    </Chapter>
  );
}

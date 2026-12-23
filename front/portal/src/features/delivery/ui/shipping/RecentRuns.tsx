import { For, Show, createMemo } from "solid-js";
import { SHARED_COLOR } from "@/features/catalog/services";
import { Chapter, Readout } from "@/shared/charts/Chapter";
import { createReader } from "@/shared/charts/reader";
import { createWidth } from "@/shared/charts/width";
import { formatDurationMs } from "@/shared/lib/time";
import type { CiRun } from "../../model";
import { laneOf, releaseName, runMs } from "../../shipping";

const HEIGHT = 130;
const AXIS = 48;
const MINUTE = 60_000;

/** One bar per recent release, as tall as it was long. */
export function RecentRuns(props: { runs: readonly CiRun[] }) {
  const { ref, width } = createWidth(620);
  const reader = createReader("runs-read");
  const says = (bar: { run: CiRun; ms: number }) =>
    `${releaseName(bar.run)}: ${formatDurationMs(bar.ms)}${bar.run.status === "failure" ? ", failed" : ""}`;
  // Oldest first, and only runs that reported both ends.
  const bars = createMemo(() => props.runs.flatMap((run) => (runMs(run) ? [{ run, ms: runMs(run)! }] : [])).reverse(), { name: "runs-bars" });
  const top = () => Math.max(MINUTE, ...bars().map((b) => b.ms));
  const plot = () => width() - AXIS;
  const column = () => plot() / Math.max(1, bars().length);
  const tall = (ms: number) => (ms / top()) * HEIGHT;
  const failed = () => bars().filter((b) => b.run.status === "failure").length;
  const lines = () => [2, 5, 8, 15, 30].filter((m) => m * MINUTE < top());

  return (
    <Chapter
      title="Recent releases"
      say={
        <p>
          The last <b>{bars().length}</b>, colored by product.{" "}
          <Show when={failed() > 0} fallback="None failed.">
            <b class="!text-destructive dark:!text-destructive-foreground">{failed()} failed.</b>
          </Show>
        </p>
      }
    >
      <div class="flex flex-col">
      <div ref={ref}>
        <svg
          width="100%"
          height={HEIGHT + 24}
          viewBox={`0 0 ${width()} ${HEIGHT + 24}`}
          role="img"
          aria-label={`How long each of the last ${bars().length} releases took`}
          class="block text-muted-foreground"
          ref={reader.ref}
        >
          <For each={lines()}>
            {(minutes) => (
              <>
                <path d={`M0 ${HEIGHT - tall(minutes * MINUTE)}H${plot()}`} stroke="var(--grid)" />
                <text x={width()} y={HEIGHT - tall(minutes * MINUTE) + 4} text-anchor="end" fill="currentColor" font-size="12">
                  {`${minutes} min`}
                </text>
              </>
            )}
          </For>
          <For each={bars()}>
            {(bar, i) => (
              <g data-part={says(bar)}>
                <rect x={i() * column()} y="0" width={column()} height={HEIGHT} fill={reader.part() === says(bar) ? "var(--reading)" : "transparent"} />
                <rect
                  x={(i() + 0.16) * column()}
                  y={HEIGHT - tall(bar.ms)}
                  width={column() * 0.68}
                  height={tall(bar.ms)}
                  rx={Math.min(4, column() * 0.2)}
                  fill={bar.run.status === "failure" ? "var(--bad)" : (laneOf(bar.run.component)?.color ?? SHARED_COLOR)}
                />
              </g>
            )}
          </For>
          <text x="0" y={HEIGHT + 19} fill="currentColor" font-size="12">
            older
          </text>
          <text x={plot()} y={HEIGHT + 19} text-anchor="end" fill="currentColor" font-size="12">
            newest
          </text>
        </svg>
      </div>
      <Readout text={reader.part()} point="a bar" />
      </div>
    </Chapter>
  );
}

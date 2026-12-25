import { For, Show, createMemo } from "solid-js";
import { databaseHours } from "../../overview";
import { formatBytes, formatHours } from "@/features/metrics/format";
import type { NeonStats } from "@/features/metrics/model";
import { timeAgo } from "@/features/delivery/stats";
import { Chapter } from "@/shared/charts/Chapter";
import { formatDurationMs as ms } from "@/shared/lib/time";

/** The service's Postgres on Neon this month: a square per hour, colored for the ones it was awake. */
export function Database(props: { color: string; stats: NeonStats }) {
  const hours = createMemo(() => databaseHours(props.stats), { name: "database-hours" });
  return (
    <Chapter
      title="Database"
      say={
        <>
          <p>
            <Show when={props.stats.storageBytes !== null}>
              It keeps <b>{formatBytes(props.stats.storageBytes)}</b>.{" "}
            </Show>
            It sleeps too, and woke up <b>{props.stats.resumes} times</b> this month
            <Show when={props.stats.resumeP50Ms} fallback=".">
              {(usual) => (
                <>
                  , usually in <b>{ms(usual())}</b>
                  <Show when={props.stats.resumeMaxMs}>{(worst) => <> and in {ms(worst())} at worst</>}</Show>.
                </>
              )}
            </Show>
          </p>
          <Show when={props.stats.lastActiveAt}>{(at) => <p>Last awake {timeAgo(at())}.</p>}</Show>
        </>
      }
    >
      <Show when={hours()} fallback={<p class="text-muted-foreground">Neon hasn't reported its hours yet.</p>}>
        {(count) => (
          <>
            <div
              role="img"
              aria-label={`Awake for ${formatHours(props.stats.activeSeconds)} of ${count().total} hours this month`}
              class="grid grid-cols-[repeat(31,minmax(0,1fr))] gap-[3px] sm:grid-cols-[repeat(62,minmax(0,1fr))]"
            >
              <For each={Array.from({ length: count().total }, (_, i) => i < count().awake)}>
                {(awake) => (
                  <i class="aspect-square rounded-[2px]" style={{ "background-color": awake ? props.color : "color-mix(in oklab, var(--muted-foreground) 18%, transparent)" }} />
                )}
              </For>
            </div>
            <p class="mt-3 text-[13px] text-muted-foreground">
              Every square is an hour of this month. Added up, it was awake for{" "}
              <span class="text-foreground">{formatHours(props.stats.activeSeconds)}</span>, the colored ones.
            </p>
          </>
        )}
      </Show>
    </Chapter>
  );
}

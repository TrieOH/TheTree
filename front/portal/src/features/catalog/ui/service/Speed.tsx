import { For, Show, createMemo } from "solid-js";
import type { EndpointStats, WorkerStats } from "@/features/metrics/model";
import { formatCount } from "@/features/metrics/format";
import { Chapter, Readout } from "@/shared/charts/Chapter";
import { logShare } from "@/shared/charts/geometry";
import { createReader } from "@/shared/charts/reader";
import { createWidth } from "@/shared/charts/width";
import { formatDurationMs as ms } from "@/shared/lib/time";

const TICKS = [1, 10, 100, 1_000, 10_000];

interface Row {
  label: string;
  /** Typical and slowest; an endpoint only has its p95. */
  from: number;
  to: number;
  thin: boolean;
  read: string;
}

/** The website, the API and its slowest endpoints, all on one scale. */
export function Speed(props: { color: string; workers: readonly WorkerStats[]; endpoints: readonly EndpointStats[] }) {
  const { ref, width } = createWidth();
  const reader = createReader("speed-read");
  const worker = (kind: "front" | "api") => props.workers.find((w) => w.kind === kind && w.wallP50Ms !== null);
  const slowest = createMemo(
    () =>
      props.endpoints
        .filter((e) => (e.p95Ms ?? 0) > 1)
        .sort((a, b) => b.p95Ms! - a.p95Ms!)
        .slice(0, 5),
    { name: "speed-endpoints" },
  );
  const rows = createMemo<Row[]>(
    () => [
      ...(["front", "api"] as const).flatMap((kind) => {
        const w = worker(kind);
        const label = kind === "front" ? "Website" : "API";
        return w
          ? [
              {
                label,
                from: w.wallP50Ms!,
                to: w.wallP99Ms ?? w.wallP50Ms!,
                thin: false,
                read: `${label}: ${ms(w.wallP50Ms!)} typical, ${ms(w.wallP99Ms ?? w.wallP50Ms!)} for the slowest 1 in 100`,
              },
            ]
          : [];
      }),
      ...slowest().map((e) => ({
        label: e.route.replace(/\{[^}]*\}/g, "*"),
        from: e.p95Ms!,
        to: e.p95Ms!,
        thin: true,
        read: `${e.method} ${e.route}: ${ms(e.p95Ms!)} at p95, ${formatCount(e.requests)} ${e.requests === 1 ? "request" : "requests"}`,
      })),
    ],
    { name: "speed-rows" },
  );
  // Names beside the bars when there is room, above them on a phone.
  const narrow = () => width() < 520;
  const left = () => (narrow() ? 8 : 228);
  const rowHeight = () => (narrow() ? 42 : 30);
  const height = () => rows().length * rowHeight() + 6;
  const x = (value: number) => left() + logShare(value) * (width() - left() - 12);
  const failed = () => worker("api")?.errors ?? 0;

  return (
    <Chapter
      title="Speed"
      say={
        <>
          <Show when={worker("api")} fallback={<p>Cloudflare hasn't reported response times yet.</p>}>
            {(api) => (
              <p>
                <Show when={worker("front")} fallback={<>The API usually answers in <b>{ms(api().wallP50Ms!)}</b>.</>}>
                  {(front) => (
                    <>
                      The website usually answers in <b>{ms(front().wallP50Ms!)}</b>, and the API in <b>{ms(api().wallP50Ms!)}</b>.
                    </>
                  )}
                </Show>
                <Show when={slowest()[0]}>
                  {(first) => (
                    <>
                      {" "}
                      The slowest endpoint took <b>{ms(first().p95Ms!)}</b> this week.
                    </>
                  )}
                </Show>
              </p>
            )}
          </Show>
          <Show when={failed() > 0}>
            <p class="text-destructive dark:text-destructive-foreground">
              {formatCount(failed())} of {formatCount(worker("api")!.requests)} API requests failed this billing cycle.
            </p>
          </Show>
        </>
      }
    >
      <div ref={ref} class="flex flex-col">
        <Show when={rows().length > 0}>
          <svg
            width="100%"
            height={height() + 24}
            viewBox={`0 0 ${width()} ${height() + 24}`}
            role="img"
            aria-label={rows()
              .map((row) => row.read)
              .join(". ")}
            class="block text-muted-foreground"
            ref={reader.ref}
          >
            <For each={TICKS}>
              {(tick, i) => (
                <>
                  <path d={`M${x(tick)} 0V${height()}`} stroke="var(--grid)" />
                  <text
                    x={i() === 0 ? x(tick) - (narrow() ? 8 : 0) : i() === TICKS.length - 1 ? width() : x(tick)}
                    y={height() + 18}
                    text-anchor={i() === 0 && narrow() ? "start" : i() === TICKS.length - 1 ? "end" : "middle"}
                    fill="currentColor"
                    font-size="12"
                  >
                    {ms(tick)}
                  </text>
                </>
              )}
            </For>
            <For each={rows()}>
              {(row, i) => {
                const y = () => i() * rowHeight() + (narrow() ? 31 : 17);
                return (
                  <g data-part={row.read}>
                    <rect x="0" y={i() * rowHeight()} width={width()} height={rowHeight()} rx="6" fill={reader.part() === row.read ? "var(--reading)" : "transparent"} />
                    <text
                      x="0"
                      y={narrow() ? y() - 13 : y() + 4.5}
                      fill={row.thin ? "currentColor" : "var(--foreground)"}
                      font-size={row.thin ? "12" : "14"}
                      class={row.thin ? "font-mono" : "font-medium"}
                    >
                      {row.label.length > 30 ? `...${row.label.slice(-27)}` : row.label}
                    </text>
                    <path
                      d={`M${row.thin ? left() : x(row.from)} ${y()}H${x(row.to)}`}
                      stroke={props.color}
                      stroke-opacity="0.32"
                      stroke-width={row.thin ? 2 : 10}
                      stroke-linecap="round"
                    />
                    <circle cx={x(row.from)} cy={y()} r={row.thin ? 4.5 : 7} fill={props.color} />
                  </g>
                );
              }}
            </For>
          </svg>
          <Readout text={reader.part()} idle="The dot is what's typical. The bar reaches the slowest 1 in 100." />
        </Show>
      </div>
    </Chapter>
  );
}

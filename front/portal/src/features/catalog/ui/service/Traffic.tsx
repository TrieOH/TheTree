import { For, Show, createMemo } from "solid-js";
import { niceCeil, smoothPath, type Point } from "@/shared/charts/geometry";
import { createReader } from "@/shared/charts/reader";
import { createWidth } from "@/shared/charts/width";
import { formatClock } from "@/shared/lib/time";
import { formatCount } from "@/features/metrics/format";
import type { Deploy } from "@/features/delivery/model";

const HOUR = 3_600_000;
const [TOP, BASE, HEIGHT] = [26, 166, 194];

/** Requests per hour over the last day, with a diamond where a release went out. */
export function Traffic(props: { name: string; color: string; hourly: readonly number[]; releases: readonly Deploy[] }) {
  const { ref, width } = createWidth(1000);
  const reader = createReader("traffic-hour");
  const at = () => (reader.part() === null ? null : Number(reader.part()));
  const now = Date.now();
  const top = () => niceCeil(Math.max(...props.hourly, 0));
  const step = () => width() / Math.max(1, props.hourly.length);
  const y = (value: number) => BASE - (value / top()) * (BASE - TOP);
  const points = createMemo<Point[]>(() => props.hourly.map((value, i) => [(i + 0.5) * step(), y(value)]), {
    name: "traffic-points",
  });
  const line = () => {
    const all = points();
    if (all.length === 0) return "";
    return `M0 ${all[0][1]}L${smoothPath(all).slice(1)}L${width()} ${all[all.length - 1][1]}`;
  };
  const hourAt = (i: number) => new Date(now - (props.hourly.length - 1 - i) * HOUR);
  const busiest = () => props.hourly.indexOf(Math.max(...props.hourly));
  const shipped = () => props.releases.filter((d) => now - Date.parse(d.at) < props.hourly.length * HOUR);
  /** What went out in one of the hours; a finger can't hover the diamonds. */
  const shippedIn = (i: number) =>
    shipped()
      .filter((d) => Math.floor(props.hourly.length - (now - Date.parse(d.at)) / HOUR) === i)
      .map((d) => `${d.tag.replace("/", " ")} ${d.status === "failure" ? "failed" : "went live"}`);
  const labels = () => (width() < 560 ? 6 : 3);

  return (
    <div ref={ref}>
      <p class="px-4 text-[13px] tabular-nums text-muted-foreground sm:px-8" aria-live="polite">
        <Show when={at() !== null} fallback="Requests per hour, last 24 hours">
          <span class="text-foreground">
            {formatCount(props.hourly[at()!])} {props.hourly[at()!] === 1 ? "request" : "requests"} from {formatClock(hourAt(at()!), "hour")}
            {shippedIn(at()!).map((text) => `, ${text}`).join("")}
          </span>
        </Show>
      </p>
      <svg
        width="100%"
        height={HEIGHT}
        viewBox={`0 0 ${width()} ${HEIGHT}`}
        role="img"
        aria-label={`${props.name}: requests per hour over the last 24 hours, ${formatCount(Math.max(...props.hourly, 0))} in the busiest`}
        class="block text-muted-foreground"
        ref={reader.ref}
      >
        <defs>
          <linearGradient id="traffic-fill" x1="0" x2="0" y1="0" y2="1">
            <stop offset="0" stop-color={props.color} stop-opacity="0.4" />
            <stop offset="1" stop-color={props.color} stop-opacity="0.03" />
          </linearGradient>
        </defs>
        <For each={[0.5, 1]}>
          {(share) => (
            <>
              <path d={`M0 ${y(top() * share)}H${width()}`} stroke="var(--grid)" stroke-dasharray="2 5" />
              <text x={width() < 640 ? 16 : 32} y={y(top() * share) + 16} fill="currentColor" font-size="12">
                {formatCount(top() * share)} an hour
              </text>
            </>
          )}
        </For>
        <path d={`${line()}L${width()} ${BASE}L0 ${BASE}Z`} fill="url(#traffic-fill)" />
        <path d={line()} fill="none" stroke={props.color} stroke-width="2.2" />
        <path d={`M0 ${BASE}H${width()}`} stroke="var(--border)" />
        <For each={[...props.hourly.keys()]}>
          {(i) => (
            <>
              <Show when={i === busiest() && props.hourly[i] > 0 && at() === null}>
                <text x={points()[i][0]} y={points()[i][1] - 9} text-anchor="middle" fill="var(--foreground)" font-size="13" font-weight="600">
                  {formatCount(props.hourly[i])}
                </text>
              </Show>
              <Show when={at() === i}>
                <path d={`M${points()[i][0]} ${TOP - 8}V${BASE}`} stroke="var(--foreground)" stroke-opacity="0.45" />
                <circle cx={points()[i][0]} cy={points()[i][1]} r="4.5" fill={props.color} stroke="var(--background)" stroke-width="2" />
              </Show>
              <Show when={i % labels() === 2 && i < props.hourly.length - 1}>
                <text x={points()[i][0]} y={HEIGHT - 8} text-anchor="middle" fill="currentColor" font-size="12">
                  {formatClock(hourAt(i), "hour")}
                </text>
              </Show>
              <rect x={i * step()} y="0" width={step()} height={HEIGHT} fill="transparent" data-part={i} />
            </>
          )}
        </For>
        <For each={shipped()}>
          {(deploy) => {
            const x = () => width() * (1 - (now - Date.parse(deploy.at)) / (props.hourly.length * HOUR));
            return (
              <path
                d={`M${x() - 5} ${BASE}L${x()} ${BASE - 6}L${x() + 5} ${BASE}L${x()} ${BASE + 6}Z`}
                fill={deploy.status === "failure" ? "var(--destructive)" : "var(--foreground)"}
                stroke="var(--background)"
                stroke-width="1.5"
              >
                <title>{`${deploy.tag} ${deploy.status === "failure" ? "failed" : "went live"} at ${formatClock(new Date(deploy.at))}`}</title>
              </path>
            );
          }}
        </For>
      </svg>
    </div>
  );
}

import { For, Show, createMemo, createSignal } from "solid-js";
import type { JSX } from "@solidjs/web";
import type { Deploy } from "@/features/delivery/model";
import type { ColdStartDay, NeonStats } from "@/features/metrics/model";
import { Readout } from "@/shared/charts/Chapter";
import { createWidth } from "@/shared/charts/width";
import { formatDurationMs as ms, formatIsoDay } from "@/shared/lib/time";
import { releaseDays } from "../../overview";

// Two charts of the same 30 days, side by side, so a release and the cold
// starts it caused line up.

const HEIGHT = 150;
const CAP_MS = 10_000;
const AXIS = 34;

function Half(props: { title: string; say: JSX.Element; read: string | null; children: JSX.Element }) {
  return (
    <section class="min-w-0">
      <h2 class="mb-1.5 font-heading text-[21px] font-semibold tracking-[-0.035em]">{props.title}</h2>
      <p class="mb-3 min-h-11 text-[14.5px] text-muted-foreground [&_b]:font-medium [&_b]:text-foreground">{props.say}</p>
      {props.children}
      <Readout text={props.read} idle="Point at a day to read it." />
    </section>
  );
}

function DayLabels(props: { first: string; width: number }) {
  return (
    <>
      <text x="0" y={HEIGHT + 19} fill="currentColor" font-size="12">
        {formatIsoDay(props.first)}
      </text>
      <text x={props.width} y={HEIGHT + 19} text-anchor="end" fill="currentColor" font-size="12">
        today
      </text>
    </>
  );
}

export function Month(props: {
  color: string;
  service: string;
  hasSite: boolean;
  coldStarts: readonly ColdStartDay[];
  database: NeonStats | null;
  deploys: readonly Deploy[];
}) {
  const { ref, width } = createWidth(420);
  const [cold, setCold] = createSignal<string | null>(null, { name: "cold-read" });
  const [release, setRelease] = createSignal<string | null>(null, { name: "release-read" });
  const days = createMemo(() => releaseDays(props.deploys), { name: "month-days" });
  const plot = () => width() - AXIS;
  const column = () => plot() / days().length;
  const center = (i: number) => (i + 0.5) * column();
  const y = (value: number) => HEIGHT - (Math.min(value, CAP_MS) / CAP_MS) * (HEIGHT - 12);
  const mine = createMemo(() => new Map(props.coldStarts.filter((c) => c.service === props.service).map((c) => [c.day, c])), {
    name: "month-cold",
  });
  const starts = () => [...mine().values()].reduce((sum, c) => sum + c.count, 0);
  const failed = () => [...mine().values()].reduce((sum, c) => sum + c.failed, 0);
  const tallest = () => Math.max(4, ...days().map((d) => d.deploys.length));
  const stack = () => Math.min(13, (HEIGHT - 14) / tallest());
  const version = (component: string) =>
    props.deploys.find((d) => d.component === component && d.status === "success")?.tag.slice(component.length + 1);
  const isSite = (deploy: Deploy) => deploy.component.endsWith("-ui");

  return (
    <div class="grid gap-x-10 gap-y-9 pb-11 md:grid-cols-2">
      <Half
        title="Waking up"
        read={cold()}
        say={
          <>
            It sleeps when nobody calls. In 30 days it woke <b>{starts()} times</b>
            <Show when={failed() > 0} fallback=", and every start worked.">
              , and <b class="!text-destructive dark:!text-destructive-foreground">{failed()} failed</b>.
            </Show>
            <Show when={props.database?.resumeP50Ms}>
              {(wake) => (
                <>
                  {" "}
                  Its database wakes in <b>{ms(wake())}</b>.
                </>
              )}
            </Show>
          </>
        }
      >
        <div ref={ref}>
          <svg
            width="100%"
            height={HEIGHT + 26}
            viewBox={`0 0 ${width()} ${HEIGHT + 26}`}
            role="img"
            aria-label={`Cold starts per day: ${starts()} in 30 days, ${failed()} failed`}
            class="block text-muted-foreground"
            onPointerLeave={() => setCold(null)}
          >
            <For each={[0, 5, 10]}>
              {(seconds) => (
                <>
                  <path d={`M0 ${y(seconds * 1000)}H${plot()}`} stroke={seconds ? "var(--grid)" : "var(--border)"} />
                  <Show when={seconds > 0}>
                    <text x={width()} y={y(seconds * 1000) + 4} text-anchor="end" fill="currentColor" font-size="12">
                      {seconds === 10 ? "10 s+" : `${seconds} s`}
                    </text>
                  </Show>
                </>
              )}
            </For>
            <For each={days()}>
              {(day, i) => (
                <Show when={mine().get(day.day)}>
                  {(c) => (
                    <g
                      onPointerEnter={() =>
                        setCold(
                          `${formatIsoDay(day.day)}: ${c().count} ${c().count === 1 ? "start" : "starts"}, ${ms(c().p50Ms)} typical, ${ms(c().p95Ms)} slowest${c().failed ? `, ${c().failed} failed` : ""}`,
                        )
                      }
                    >
                      <rect x={i() * column()} y="0" width={column()} height={HEIGHT} fill="transparent" />
                      <path
                        d={`M${center(i())} ${y(c().p50Ms)}V${y(c().p95Ms)}`}
                        stroke={props.color}
                        stroke-opacity="0.32"
                        stroke-width="5.5"
                        stroke-linecap="round"
                      />
                      <circle cx={center(i())} cy={y(c().p50Ms)} r="4" fill={props.color} />
                      <Show when={c().failed > 0}>
                        <circle cx={center(i())} cy={HEIGHT} r="4.5" class="fill-destructive dark:fill-destructive-foreground" />
                      </Show>
                    </g>
                  )}
                </Show>
              )}
            </For>
            <DayLabels first={days()[0].day} width={plot()} />
          </svg>
        </div>
      </Half>

      <Half
        title="Releases"
        read={release()}
        say={
          <>
            <b>{props.deploys.length}</b> in 30 days.
            <Show when={version(props.service)}>
              {(v) => (
                <>
                  {" "}
                  The API is on <b>{v()}</b>
                  <Show when={props.hasSite && version(`${props.service}-ui`)} fallback=".">
                    {(site) => (
                      <>
                        , and the website, drawn hollow, is on <b>{site()}</b>.
                      </>
                    )}
                  </Show>
                </>
              )}
            </Show>
          </>
        }
      >
        <svg
          width="100%"
          height={HEIGHT + 26}
          viewBox={`0 0 ${width()} ${HEIGHT + 26}`}
          role="img"
          aria-label={`Releases per day: ${props.deploys.length} in 30 days`}
          class="block text-muted-foreground"
          onPointerLeave={() => setRelease(null)}
        >
          <For each={days()}>
            {(day, i) => (
              <g
                onPointerEnter={() =>
                  setRelease(
                    `${formatIsoDay(day.day)}: ${
                      day.deploys
                        .map((d) => `${isSite(d) ? "website " : ""}${d.tag.slice(d.component.length + 1)}${d.status === "failure" ? " (failed)" : ""}`)
                        .join(", ") || "nothing released"
                    }`,
                  )
                }
              >
                <rect x={i() * column()} y="0" width={column()} height={HEIGHT} fill="transparent" />
                <Show when={day.deploys.length > 0} fallback={<circle cx={center(i())} cy={HEIGHT - 8} r="1.5" fill="var(--border)" />}>
                  <For each={day.deploys}>
                    {(deploy, n) => (
                      <circle
                        cx={center(i())}
                        cy={HEIGHT - 8 - n() * stack()}
                        r="4.4"
                        fill={isSite(deploy) ? "var(--background)" : deploy.status === "failure" ? "var(--destructive)" : props.color}
                        stroke={isSite(deploy) ? (deploy.status === "failure" ? "var(--destructive)" : props.color) : "none"}
                        stroke-width="1.7"
                      />
                    )}
                  </For>
                </Show>
              </g>
            )}
          </For>
          <DayLabels first={days()[0].day} width={plot()} />
        </svg>
      </Half>
    </div>
  );
}

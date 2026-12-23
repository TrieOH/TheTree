import { createFileRoute } from "@tanstack/solid-router";
import { Table } from "@trieoh/ui-solid";
import type { JSX } from "@solidjs/web";
import { Show, createSignal, type Accessor } from "solid-js";
import { findService } from "@/features/catalog/services";
import { timeAgo } from "@/features/delivery/stats";
import { loadMetrics } from "@/features/metrics/api";
import { WORKER_ERROR_SHARE } from "@/features/metrics/attention";
import { summarize } from "@/features/metrics/cold-starts";
import { formatBytes, formatCount, formatHours, formatMs, formatPercent } from "@/features/metrics/format";
import type { MetricsPayload, WorkerStats } from "@/features/metrics/model";
import { EndpointTable, ProblemTable } from "@/features/metrics/ui/LatencyTables";
import { ServiceLanes } from "@/features/metrics/ui/ServiceLanes";
import { Chapter } from "@/shared/charts/Chapter";

export const Route = createFileRoute("/metrics")({
  loader: () => loadMetrics(),
  head: () => ({ meta: [{ title: "Side by side · TrieOH dev" }] }),
  component: SideBySide,
});

/** Every number we keep, for all the products at once. A product's own page tells its story. */
function SideBySide() {
  const data = Route.useLoaderData();
  return (
    <div class="mx-auto max-w-[1080px] px-4 pt-7 sm:px-8">
      <h1 class="font-heading text-[28px] font-semibold leading-tight tracking-[-0.045em]">Side by side</h1>
      <p class="mb-8 mt-1 text-muted-foreground">
        <Show when={data().syncedAt} fallback="Nothing has been read from Cloudflare, Neon and Grafana yet.">
          {(at) => <>The same numbers for every product, read from Cloudflare, Neon and Grafana {timeAgo(at())}.</>}
        </Show>
      </p>
      <Show when={data().syncedAt}>
        <Chapter title="Today" say={<p>The last 24 hours, on one clock. Each strip is as tall as its own busiest hour.</p>}>
          <ServiceLanes services={data().services} />
        </Chapter>
        <Show when={data().endpoints.length > 0}>
          <Chapter title="Slowest endpoints" say={<p>The last 7 days. 1 call in 20 took longer than this on the worst day.</p>}>
            <Few of={data().endpoints}>{(rows) => <EndpointTable endpoints={rows()} showService />}</Few>
          </Chapter>
        </Show>
        <Show when={data().problems.length > 0}>
          <Chapter title="Most common errors" say={<p>What the APIs answered when they said no, in the last 7 days.</p>}>
            <Few of={data().problems}>{(rows) => <ProblemTable problems={rows()} showService />}</Few>
          </Chapter>
        </Show>
        <Show when={data().coldStarts.length > 0}>
          <Chapter title="Waking up" say={<p>An API sleeps when nobody calls it. The first call waits for it to start. The last 7 days.</p>}>
            <WakingUp data={data()} />
          </Chapter>
        </Show>
        <Chapter title="Databases" say={<p>One per API, on Neon, this month. They sleep too.</p>}>
          <Databases neon={data().neon} />
        </Chapter>
        <Chapter
          title="Workers"
          say={<p>The code in front of each API and website, this billing cycle. An API's time includes waiting for it to wake up.</p>}
        >
          <Workers workers={data().workers} />
        </Chapter>
      </Show>
    </div>
  );
}

const FEW = 8;

/** The top of a long table, and the rest for who asks. */
function Few<T>(props: { of: T[]; children: (rows: Accessor<T[]>) => JSX.Element }) {
  const [all, setAll] = createSignal(false, { name: "table-all" });
  return (
    <>
      <div class="overflow-x-auto">{props.children(() => (all() ? props.of : props.of.slice(0, FEW)))}</div>
      <Show when={!all() && props.of.length > FEW}>
        <button type="button" class="mt-3 font-medium text-accent hover:underline" onClick={() => setAll(true)}>
          Show all {props.of.length}
        </button>
      </Show>
    </>
  );
}

const number = "whitespace-nowrap tabular-nums";
const quiet = `${number} text-muted-foreground`;

function WakingUp(props: { data: MetricsPayload }) {
  const rows = () =>
    props.data.services
      .map((service) => ({ id: service.id, week: summarize(props.data.coldStarts, service.id, 7) }))
      .filter((row) => row.week.count > 0);
  return (
    <div class="overflow-x-auto">
      <Table
        caption="Cold starts in the last 7 days"
        items={rows()}
        columns={[
          { id: "service", header: "API", class: "font-medium", cell: (row) => findService(row.id)?.name },
          { id: "starts", header: "Times", align: "right", class: number, cell: (row) => row.week.count },
          {
            id: "failed",
            header: "Failed",
            align: "right",
            class: (row) => (row.week.failed > 0 ? `${number} text-warn` : quiet),
            cell: (row) => row.week.failed || "none",
          },
          { id: "typical", header: "Usual wait", align: "right", class: number, cell: (row) => formatMs(row.week.typicalMs) },
          { id: "worst", header: "Slow ones", align: "right", class: quiet, cell: (row) => formatMs(row.week.worstP95Ms) },
        ]}
      />
    </div>
  );
}

function Databases(props: { neon: MetricsPayload["neon"] }) {
  return (
    <div class="overflow-x-auto">
      <Table
        caption="Databases"
        items={props.neon}
        columns={[
          { id: "service", header: "API", class: "font-medium", cell: (p) => findService(p.service)?.name },
          { id: "storage", header: "Stored", align: "right", class: number, cell: (p) => formatBytes(p.storageBytes) },
          { id: "awake", header: "Awake", align: "right", class: number, cell: (p) => formatHours(p.activeSeconds) },
          { id: "asleep", header: "Asleep", align: "right", class: quiet, cell: (p) => formatPercent(p.suspendedShare, 1) },
          { id: "resumes", header: "Woke up", align: "right", class: number, cell: (p) => p.resumes },
          { id: "wake", header: "Usual wait", align: "right", class: number, cell: (p) => formatMs(p.resumeP50Ms) },
          { id: "wake-max", header: "Slowest", align: "right", class: quiet, cell: (p) => formatMs(p.resumeMaxMs) },
          {
            id: "active",
            header: "Last awake",
            align: "right",
            class: "whitespace-nowrap text-muted-foreground",
            cell: (p) => (p.lastActiveAt ? timeAgo(p.lastActiveAt) : "never"),
          },
        ]}
      />
    </div>
  );
}

const KIND: Record<WorkerStats["kind"], string> = { front: "website", api: "API", portal: "this portal", other: "" };

function Workers(props: { workers: readonly WorkerStats[] }) {
  // Workers outside the platform (personal projects on the same account) stay off the portal.
  const shown = () => props.workers.filter((w) => w.kind !== "other");
  const share = (w: WorkerStats) => (w.requests ? w.errors / w.requests : 0);
  return (
    <div class="overflow-x-auto">
      <Table
        caption="Workers this billing cycle"
        items={shown()}
        columns={[
          {
            id: "worker",
            header: "Worker",
            class: "whitespace-nowrap",
            cell: (w) => (
              <>
                <span class="font-medium">{(w.service && findService(w.service)?.name) || w.script}</span>{" "}
                <span class="text-muted-foreground">{KIND[w.kind]}</span>
              </>
            ),
          },
          { id: "requests", header: "Requests", align: "right", class: number, cell: (w) => formatCount(w.requests) },
          {
            id: "errors",
            header: "Failed",
            align: "right",
            class: (w) => (share(w) > WORKER_ERROR_SHARE ? `${number} text-warn` : quiet),
            title: (w) => `${formatCount(w.errors)} of ${formatCount(w.requests)}`,
            cell: (w) => (w.errors > 0 ? formatPercent(share(w), 1) : "none"),
          },
          { id: "wall", header: "Usual time", align: "right", class: number, cell: (w) => formatMs(w.wallP50Ms) },
          { id: "wall99", header: "Slowest 1 in 100", align: "right", class: quiet, cell: (w) => formatMs(w.wallP99Ms) },
          { id: "cpu", header: "CPU", align: "right", class: quiet, cell: (w) => formatMs(w.cpuP99Ms) },
        ]}
      />
    </div>
  );
}

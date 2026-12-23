import { Link, createFileRoute } from "@tanstack/solid-router";
import { ToggleGroup } from "@trieoh/ui-solid";
import { Show, createMemo, createSignal } from "solid-js";
import { loadDelivery } from "@/features/delivery/api";
import { pipelineNumbers } from "@/features/delivery/pipeline";
import { runMs, timeline } from "@/features/delivery/shipping";
import { median } from "@/features/delivery/stats";
import { Checks } from "@/features/delivery/ui/shipping/Checks";
import { OtherNumbers } from "@/features/delivery/ui/shipping/OtherNumbers";
import { RecentRuns } from "@/features/delivery/ui/shipping/RecentRuns";
import { Steps } from "@/features/delivery/ui/shipping/Steps";
import { loadMetrics } from "@/features/metrics/api";
import { formatDurationMs } from "@/shared/lib/time";

export const Route = createFileRoute("/shipping/time")({
  loader: async () => {
    const [delivery, metrics] = await Promise.all([loadDelivery(), loadMetrics().catch(() => null)]);
    return { ci: delivery.ci, minutes: metrics?.usage.find((u) => u.resource === "ci_minutes") ?? null };
  },
  head: () => ({ meta: [{ title: "How long a release takes · TrieOH dev" }] }),
  component: TimePage,
});

const KINDS = [
  { type: "service", label: "APIs", one: "An API" },
  { type: "front", label: "Websites", one: "A website" },
  { type: "sdk", label: "SDKs", one: "An SDK" },
  { type: "pages", label: "Pages", one: "A small site" },
];

function TimePage() {
  const data = Route.useLoaderData();
  const kinds = createMemo(() => KINDS.filter((k) => data().ci.runs.some((r) => r.type === k.type)), { name: "time-kinds" });
  const [picked, setPicked] = createSignal("service", { name: "time-kind" });
  const kind = () => kinds().find((k) => k.type === picked()) ?? kinds()[0] ?? KINDS[0];
  const runs = createMemo(() => data().ci.runs.filter((r) => r.type === kind().type), { name: "time-runs" });
  const usual = () => median(runs().flatMap((r) => (r.status === "success" ? (runMs(r) ?? []) : [])));
  const steps = createMemo(() => timeline(data().ci.steps.filter((s) => s.type === kind().type)), { name: "time-steps" });
  const numbers = createMemo(() => pipelineNumbers(data().ci.metrics.filter((m) => m.type === kind().type)), { name: "time-numbers" });

  return (
    <div class="px-4 pt-7 sm:px-8">
      <header class="flex flex-wrap items-start justify-between gap-x-6 gap-y-4 pb-9">
        <div>
          <h1 class="mb-1 font-heading text-[26px] font-semibold leading-tight tracking-[-0.035em]">
            <Show when={usual()} fallback="How long a release takes">
              {(ms) => (
                <>
                  {kind().one} release takes about {formatDurationMs(Math.round(ms() / 10_000) * 10_000)}
                </>
              )}
            </Show>
          </h1>
          <Show when={steps().longest}>
            {(step) => (
              <p class="text-muted-foreground">
                The longest step is "{step().name}", at {formatDurationMs(step().medianMs)}.
              </p>
            )}
          </Show>
        </div>
        <Show when={kinds().length > 1}>
          <ToggleGroup
            ariaLabel="Kind of release"
            items={kinds().map((k) => ({ value: k.type, label: k.label }))}
            value={kind().type}
            onChange={setPicked}
          />
        </Show>
      </header>
      <Show when={runs().length > 0} fallback={<p class="pb-10 text-muted-foreground">No release has reported its times yet.</p>}>
        <Steps timeline={steps()} />
        <RecentRuns runs={runs()} />
        <Show when={numbers().tests.length > 0 || numbers().findings}>
          <Checks numbers={numbers()} />
        </Show>
        <OtherNumbers items={numbers().other} />
      </Show>
      <Show when={data().minutes}>
        {(minutes) => (
          <Link to="/usage" class="mb-10 grid grid-cols-[1fr_auto] gap-2.5 rounded-xl bg-card px-[18px] py-4 hover:bg-muted">
            <span>CI minutes this month</span>
            <span class="tabular-nums text-muted-foreground">
              <b class="font-semibold text-foreground">{Math.round(minutes().used).toLocaleString("en")}</b> of{" "}
              {minutes().included.toLocaleString("en")}
            </span>
            <i class="col-span-2 h-1.5 overflow-hidden rounded-full bg-background">
              <i class="block h-full rounded-full bg-accent" style={{ width: `${Math.min(1, minutes().used / minutes().included) * 100}%` }} />
            </i>
          </Link>
        )}
      </Show>
    </div>
  );
}

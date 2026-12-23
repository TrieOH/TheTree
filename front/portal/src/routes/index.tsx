import { Link, createFileRoute } from "@tanstack/solid-router";
import { For, Show, createMemo, createSignal } from "solid-js";
import { readPullTitle } from "@/features/catalog/overview";
import { findService, type ServiceId } from "@/features/catalog/services";
import { loadDelivery } from "@/features/delivery/api";
import type { DeliveryPayload } from "@/features/delivery/model";
import { laneOf } from "@/features/delivery/shipping";
import { loadIssues } from "@/features/issues/api";
import { isOpen, type IssuesPayload } from "@/features/issues/model";
import { loadMetrics } from "@/features/metrics/api";
import type { MetricsPayload } from "@/features/metrics/model";
import { happenings, needsALook } from "@/features/today/model";
import { Dial } from "@/features/today/ui/Dial";
import { Feed } from "@/features/today/ui/Feed";
import { localDay } from "@/shared/charts/days";
import { TargetLink } from "@/shared/ui/target-link";

export const Route = createFileRoute("/")({
  // Today renders whatever loads; a source that fails just leaves its part out.
  loader: async (): Promise<{
    issues: IssuesPayload | null;
    metrics: MetricsPayload | null;
    delivery: DeliveryPayload | null;
  }> => {
    const [issues, metrics, delivery] = await Promise.all([
      loadIssues().catch(() => null),
      loadMetrics().catch(() => null),
      loadDelivery().catch(() => null),
    ]);
    return { issues, metrics, delivery };
  },
  component: Today,
});

/** Things that need a look before "show more". */
const LISTED = 6;

function Today() {
  const data = Route.useLoaderData();
  const [only, setOnly] = createSignal<ServiceId | null>(null, { name: "today-only" });
  const [all, setAll] = createSignal(false, { name: "today-all-looks" });
  const looks = createMemo(() => needsALook(data().metrics, data().delivery).filter((l) => only() === null || l.service === only()), {
    name: "today-looks",
  });
  const lately = createMemo(() => happenings(data()).filter((h) => only() === null || h.service === only()), { name: "today-lately" });
  const mine = (service: string | null | undefined) => only() === null || service === only();
  const counts = createMemo(
    () => {
      const { issues, delivery } = data();
      const today = localDay(new Date());
      return [
        issues && {
          to: "/issues",
          count: issues.issues.filter((i) => isOpen(i) && i.priority === 1 && mine(i.service)).length,
          one: "urgent issue",
          many: "urgent issues",
        },
        delivery && {
          to: "/shipping/pulls",
          count: delivery.pulls.filter((p) => p.state === "open" && mine(laneOf(readPullTitle(p.title).scope ?? "")?.id)).length,
          one: "pull request open",
          many: "pull requests open",
        },
        delivery && {
          to: "/shipping",
          count: delivery.deploys.filter((d) => {
            const lane = laneOf(d.component);
            return lane && mine(lane.id) && localDay(new Date(d.at)) === today;
          }).length,
          one: "release today",
          many: "releases today",
        },
      ].filter((c) => c !== null);
    },
    { name: "today-counts" },
  );

  return (
    <div class="lg:grid lg:grid-cols-[468px_minmax(0,1fr)]">
      <h1 class="sr-only">Today</h1>
      <div class="px-4 pb-7 pt-3 sm:px-6 lg:sticky lg:top-14 lg:h-[calc(100dvh-3.5rem)] lg:overflow-y-auto lg:[scrollbar-width:thin]">
        <Show when={data().metrics} fallback={<p class="py-10 text-center text-muted-foreground">Traffic can't be read right now.</p>}>
          {(metrics) => <Dial services={metrics().services} only={only()} onOnly={setOnly} />}
        </Show>
        <ul class="mt-3 grid grid-cols-3 divide-x divide-border border-y border-border">
          <For each={counts()} keyed={(count) => count.to}>
            {(count) => (
              <li>
                <Link to={count().to as never} class="group block px-3 py-2.5 text-[13px] leading-snug text-muted-foreground">
                  <b class="block font-heading text-[25px] font-semibold leading-tight tracking-[-0.04em] tabular-nums text-foreground group-hover:text-accent">
                    {count().count}
                  </b>
                  {count().count === 1 ? count().one : count().many}
                </Link>
              </li>
            )}
          </For>
        </ul>
        <section class="mt-5">
          <h2 class="mb-1 font-heading text-[19px] font-semibold tracking-[-0.03em]">Needs a look</h2>
          <Show when={looks().length > 0} fallback={<p class="py-2 text-muted-foreground">All quiet.</p>}>
            <ul class="divide-y divide-border">
              <For each={looks().slice(0, all() ? undefined : LISTED)} keyed={(look) => look.id}>
                {(look) => (
                  <li>
                    <TargetLink target={look().target} class="flex gap-2.5 py-2 leading-snug hover:text-accent">
                      <i
                        class="mt-[7px] size-2 shrink-0 rounded-full"
                        style={{ "background-color": look().tone === "destructive" ? "var(--bad)" : "var(--warn)" }}
                      />
                      <span class="min-w-0 [overflow-wrap:anywhere]">{look().text}</span>
                    </TargetLink>
                  </li>
                )}
              </For>
            </ul>
            <Show when={!all() && looks().length > LISTED}>
              <button type="button" class="mt-1.5 font-medium text-accent hover:underline" onClick={() => setAll(true)}>
                Show {looks().length - LISTED} more
              </button>
            </Show>
          </Show>
        </section>
      </div>
      <div class="min-h-[calc(100dvh-3.5rem)] border-border bg-card max-lg:border-t lg:border-l">
        <Feed title={only() ? `${findService(only()!)!.name} lately` : "What happened"} happenings={lately()} />
      </div>
    </div>
  );
}

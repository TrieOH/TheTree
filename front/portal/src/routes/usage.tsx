import { createFileRoute } from "@tanstack/solid-router";
import { loadMetrics } from "@/features/metrics/api";
import { PlanUsage } from "@/features/metrics/ui/PlanUsage";

export const Route = createFileRoute("/usage")({
  loader: () => loadMetrics(),
  head: () => ({ meta: [{ title: "Plan usage · TrieOH dev" }] }),
  component: UsagePage,
});

function UsagePage() {
  const data = Route.useLoaderData();
  return (
    <div class="mx-auto max-w-[1080px] px-4 pb-10 pt-7 sm:px-8">
      <h1 class="font-heading text-[28px] font-semibold leading-tight tracking-[-0.045em]">Plan usage</h1>
      <PlanUsage usage={data().usage} cycle={data().cycle} />
    </div>
  );
}

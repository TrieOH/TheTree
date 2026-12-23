import { createFileRoute } from "@tanstack/solid-router";
import { ServiceMap } from "@/features/catalog/ui/ServiceMap";
import { loadMetrics } from "@/features/metrics/api";

export const Route = createFileRoute("/services/")({
  loader: async () => ({ metrics: (await loadMetrics().catch(() => null))?.services ?? [] }),
  head: () => ({ meta: [{ title: "Services · TrieOH dev" }] }),
  component: ServicesPage,
});

function ServicesPage() {
  const data = Route.useLoaderData();
  return (
    <div class="px-4 pb-10 pt-6 sm:px-8">
      <h1 class="font-heading text-[28px] font-semibold leading-tight tracking-[-0.045em]">Map</h1>
      <p class="mb-5 mt-1 text-muted-foreground">What each product needs from the others.</p>
      <ServiceMap metrics={data().metrics} />
    </div>
  );
}

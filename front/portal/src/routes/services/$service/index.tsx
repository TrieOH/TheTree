import { createFileRoute, notFound } from "@tanstack/solid-router";
import { For, Show } from "solid-js";
import ArrowIcon from "~icons/lucide/arrow-up-right";
import { loadApi } from "@/features/api-reference/model";
import { apiAreas, mergedFor } from "@/features/catalog/overview";
import { REPO_URL, findService } from "@/features/catalog/services";
import { Areas } from "@/features/catalog/ui/service/Areas";
import { Changed } from "@/features/catalog/ui/service/Changed";
import { Database } from "@/features/catalog/ui/service/Database";
import { Month } from "@/features/catalog/ui/service/Month";
import { OpenIssues } from "@/features/catalog/ui/service/OpenIssues";
import { Speed } from "@/features/catalog/ui/service/Speed";
import { Traffic } from "@/features/catalog/ui/service/Traffic";
import { loadDelivery } from "@/features/delivery/api";
import { loadIssues } from "@/features/issues/api";
import { isOpen } from "@/features/issues/model";
import { loadMetrics } from "@/features/metrics/api";
import { formatCount } from "@/features/metrics/format";

const MONTH = 30 * 86_400_000;

export const Route = createFileRoute("/services/$service/")({
  loader: async ({ params }) => {
    const service = findService(params.service);
    if (!service) throw notFound();
    // One source being down leaves its chapters out, not the page.
    const [issues, delivery, metrics, api] = await Promise.all([
      loadIssues().catch(() => null),
      loadDelivery().catch(() => null),
      loadMetrics().catch(() => null),
      loadApi(service.id).catch(() => null),
    ]);
    const mine = <T extends { service: string | null }>(rows: readonly T[] | undefined) =>
      rows?.filter((row) => row.service === service.id) ?? [];
    return {
      service,
      metrics: metrics?.services.find((s) => s.id === service.id) ?? null,
      workers: mine(metrics?.workers),
      endpoints: mine(metrics?.endpoints),
      problems: mine(metrics?.problems),
      coldStarts: mine(metrics?.coldStarts),
      database: metrics?.neon.find((n) => n.service === service.id) ?? null,
      deploys:
        delivery?.deploys.filter(
          (d) => (d.component === service.id || d.component === `${service.id}-ui`) && Date.now() - Date.parse(d.at) < MONTH,
        ) ?? [],
      merged: delivery ? mergedFor(delivery.pulls, service.id) : [],
      issues: mine(issues?.issues).filter(isOpen),
      areas: api ? apiAreas(api) : [],
    };
  },
  head: ({ loaderData }) => ({ meta: [{ title: `${loaderData?.service.name ?? "Service"} · TrieOH dev` }] }),
  component: ServicePage,
});

function ServicePage() {
  const data = Route.useLoaderData();
  const service = () => data().service;
  const errors = () => data().metrics?.errors24h ?? 0;
  const links = () => [
    ...(service().front ? [{ label: "Website", href: service().front! }] : []),
    { label: "Code", href: `${REPO_URL}/tree/main/${service().dir}` },
    { label: "Docs", href: `/services/${service().id}/docs` },
  ];

  return (
    // Keyed, so moving to another service starts its charts afresh.
    <Show when={service()} keyed>
      <header class="flex flex-wrap items-start justify-between gap-x-8 gap-y-3 px-4 pb-4 pt-6 sm:px-8">
        <div>
          <h1 class="font-heading text-[36px] font-semibold leading-none tracking-[-0.055em] sm:text-[42px]" style={{ color: service().color }}>
            {service().name}
          </h1>
          <p class="mt-2 text-muted-foreground">{service().role}</p>
        </div>
        <div class="sm:text-right">
          <Show when={data().metrics} fallback={<p class="text-muted-foreground">No traffic numbers yet.</p>}>
            {(m) => (
              <p class="flex items-baseline gap-2 text-[13.5px] text-muted-foreground sm:block">
                <b class="font-heading text-[30px] font-semibold leading-tight tracking-[-0.045em] tabular-nums text-foreground sm:block">
                  {formatCount(m().requests24h ?? 0)}
                </b>
                requests today,{" "}
                <Show when={errors() > 0} fallback="no errors">
                  <span class="text-warn">
                    {errors()} {errors() === 1 ? "error" : "errors"}
                  </span>
                </Show>
              </p>
            )}
          </Show>
          <p class="mt-1.5 flex gap-4 text-[13.5px] font-medium text-muted-foreground sm:justify-end">
            <For each={links()}>
              {(link) => (
                <a
                  href={link.href}
                  target={link.href.startsWith("/") ? undefined : "_blank"}
                  rel="noopener"
                  class="inline-flex items-center gap-1 hover:text-accent"
                >
                  {link.label}
                  <Show when={!link.href.startsWith("/")}>
                    <ArrowIcon class="size-3.5 opacity-70" aria-hidden="true" />
                  </Show>
                </a>
              )}
            </For>
          </p>
        </div>
      </header>

      <Show when={data().metrics?.hourly.length}>
        <Traffic name={service().name} color={service().color} hourly={data().metrics!.hourly} releases={data().deploys} />
      </Show>

      <div class="mx-auto max-w-[1080px] px-4 pt-8 sm:px-8">
        <Speed color={service().color} workers={data().workers} endpoints={data().endpoints} />
        <Month
          color={service().color}
          service={service().id}
          hasSite={!!service().front}
          coldStarts={data().coldStarts}
          deploys={data().deploys}
        />
        <Show when={data().database}>{(stats) => <Database color={service().color} stats={stats()} />}</Show>
        <Show when={data().merged.length > 0}>
          <Changed pulls={data().merged} />
        </Show>
        <Show when={data().issues.length > 0}>
          <OpenIssues color={service().color} issues={data().issues} />
        </Show>
        <Show when={data().areas.length > 0}>
          <Areas service={service().id} color={service().color} areas={data().areas} problems={data().problems} />
        </Show>
      </div>
    </Show>
  );
}

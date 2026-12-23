import { readPullTitle } from "@/features/catalog/overview";
import { SHARED_COLOR, findService } from "@/features/catalog/services";
import { needsAttention as deliveryAttention, type DeliveryTab } from "@/features/delivery/attention";
import { pullUrl, type DeliveryPayload } from "@/features/delivery/model";
import { laneOf, releaseKey, releaseName } from "@/features/delivery/shipping";
import { ownerOf } from "@/features/issues/stats";
import type { IssuesPayload } from "@/features/issues/model";
import { needsAttention as metricsAttention, type MetricsTab } from "@/features/metrics/attention";
import type { MetricsPayload } from "@/features/metrics/model";
import { localDay } from "@/shared/charts/days";

// What Today says, put together from the three payloads. Any of them can be
// missing: the page then says less, not nothing.

/** Where a row leads: a page of the portal, or another site. */
export type Target = { to: string; search?: Record<string, string> } | { href: string };

export interface Look {
  id: string;
  tone: "warning" | "destructive";
  text: string;
  service: string | null;
  target: Target;
}

const METRICS_PAGE: Partial<Record<MetricsTab, string>> = { usage: "/usage" };
const DELIVERY_PAGE: Record<DeliveryTab, string> = {
  production: "/shipping",
  releases: "/shipping",
  pipelines: "/shipping/time",
  pulls: "/shipping/pulls",
};

/** Beyond this many, pull requests waiting for a review become one line. */
const LISTED_PULLS = 1;

/** Everything that deserves a look, serious things first. */
export function needsALook(metrics: MetricsPayload | null, delivery: DeliveryPayload | null, now = new Date()): Look[] {
  const looks: Look[] = [];
  for (const item of metrics?.syncedAt ? metricsAttention(metrics, now) : []) {
    const service = item.service ?? null;
    looks.push({
      id: item.id,
      tone: item.tone,
      text: item.text,
      service,
      target: { to: METRICS_PAGE[item.tab] ?? (service ? `/services/${service}` : "/services") },
    });
  }
  const items = delivery ? deliveryAttention(delivery, now) : [];
  const waiting = items.filter((item) => item.tab === "pulls");
  for (const item of items) {
    if (item.tab === "pulls" && waiting.length > LISTED_PULLS) continue;
    const release = item.ref !== undefined && delivery!.deploys.some((deploy) => deploy.tag === item.ref);
    looks.push({
      id: item.id,
      tone: item.tone,
      text: item.text,
      service: item.service ?? null,
      target: { to: DELIVERY_PAGE[item.tab], ...(release ? { search: { release: item.ref! } } : {}) },
    });
  }
  if (waiting.length > LISTED_PULLS) {
    looks.push({
      id: "pulls-waiting",
      tone: "warning",
      text: `${waiting.length} pull requests have waited more than 2 days for a review.`,
      service: null,
      target: { to: DELIVERY_PAGE.pulls },
    });
  }
  return looks.sort((a, b) => Number(b.tone === "destructive") - Number(a.tone === "destructive"));
}

export type Source = "GitHub" | "Linear" | "Cloudflare";
export type HappeningKind = "released" | "failed" | "merged" | "opened" | "closed";

export interface Happening {
  id: string;
  kind: HappeningKind;
  source: Source;
  /** ISO; null for something only known by its day. */
  at: string | null;
  /** YYYY-MM-DD, on the reader's calendar. */
  day: string;
  title: string;
  detail: string;
  service: string | null;
  color: string;
  target: Target;
}

/** Work nobody outside the repo would notice. */
const QUIET = new Set(["docs", "chore", "style", "ci", "test", "build", "refactor"]);

/** What happened over the last `days` days, newest first. */
export function happenings(
  { metrics, delivery, issues }: { metrics: MetricsPayload | null; delivery: DeliveryPayload | null; issues: IssuesPayload | null },
  days = 7,
  now = new Date(),
): Happening[] {
  const first = localDay(new Date(now.getFullYear(), now.getMonth(), now.getDate() - (days - 1)));
  const found: Happening[] = [];
  const add = (happening: Omit<Happening, "day"> & { day?: string }) => {
    const day = happening.day ?? localDay(new Date(happening.at!));
    if (day >= first) found.push({ ...happening, day });
  };

  for (const deploy of delivery?.deploys ?? []) {
    const lane = laneOf(deploy.component);
    if (!lane || deploy.status === "cancelled") continue;
    const failed = deploy.status === "failure";
    add({
      id: `release-${releaseKey(deploy)}`,
      kind: failed ? "failed" : "released",
      source: "GitHub",
      at: deploy.at,
      title: `${releaseName(deploy)} ${failed ? "failed to release" : "is live"}`,
      detail: `Released by ${deploy.actor}`,
      service: lane.id,
      color: lane.color,
      target: { to: "/shipping", search: { release: releaseKey(deploy) } },
    });
  }

  for (const pull of delivery?.pulls ?? []) {
    const { type, scope, text } = readPullTitle(pull.title);
    if (!pull.mergedAt || (type && QUIET.has(type))) continue;
    const lane = scope ? laneOf(scope) : undefined;
    add({
      id: `pull-${pull.number}`,
      kind: "merged",
      source: "GitHub",
      at: pull.mergedAt,
      title: text,
      detail: `Pull request ${pull.number} merged`,
      service: lane?.id ?? null,
      color: lane?.color ?? SHARED_COLOR,
      target: { href: pullUrl(pull.number) },
    });
  }

  for (const issue of issues?.issues ?? []) {
    const { color } = ownerOf(issue);
    const base = {
      source: "Linear" as const,
      title: issue.title,
      service: issue.service,
      color,
      target: { href: issue.url ?? "https://linear.app/trieoh" },
    };
    add({ ...base, id: `opened-${issue.id}`, kind: "opened", at: issue.createdAt, detail: `${issue.identifier} opened` });
    if (issue.completedAt) {
      add({ ...base, id: `closed-${issue.id}`, kind: "closed", at: issue.completedAt, detail: `${issue.identifier} closed` });
    }
  }

  for (const cold of metrics?.coldStarts ?? []) {
    const service = findService(cold.service);
    if (!service || cold.failed === 0) continue;
    add({
      id: `cold-${cold.service}-${cold.day}`,
      kind: "failed",
      source: "Cloudflare",
      at: null,
      day: cold.day,
      title: `${service.name} failed to wake up ${cold.failed === 1 ? "once" : `${cold.failed} times`}`,
      detail: `Of ${cold.count} ${cold.count === 1 ? "start" : "starts"} that day`,
      service: service.id,
      color: service.color,
      target: { to: `/services/${service.id}` },
    });
  }

  // Within a day, things without a time go last.
  return found.sort((a, b) => b.day.localeCompare(a.day) || (b.at ?? "").localeCompare(a.at ?? ""));
}

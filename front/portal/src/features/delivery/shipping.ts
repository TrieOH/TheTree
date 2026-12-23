import { SERVICES, SHARED_COLOR, type ServiceId } from "@/features/catalog/services";
import { readPullTitle } from "@/features/catalog/overview";
import { versionOf } from "./releases";
import type { CiRun, CiStepStat, Deploy } from "./model";
import { stepLabel } from "./pipeline";

// What the Shipping pages draw, worked out from GET /api/delivery.

export interface Lane {
  id: ServiceId | "portal";
  name: string;
  color: string;
}

/** Everything that ships often enough to follow: the products and this portal. */
export const LANES: readonly Lane[] = [
  ...SERVICES.map(({ id, name, color }) => ({ id, name, color })),
  { id: "portal", name: "Portal", color: SHARED_COLOR },
];

export const laneOf = (component: string): Lane | undefined =>
  LANES.find((lane) => component === lane.id || component === `${lane.id}-ui`);

/** A product's website, as opposed to its API. The portal is only a website, so it doesn't count. */
export const isSite = (component: string): boolean => component.endsWith("-ui") && component !== "portal-ui";

/** `identityx-ui` → `IdentityX website` */
export function componentName(component: string): string {
  const lane = laneOf(component);
  return lane ? `${lane.name}${isSite(component) ? " website" : ""}` : component;
}

export const releaseName = (item: Pick<Deploy, "component" | "tag">): string =>
  `${componentName(item.component)} ${versionOf(item.tag)}`;

/**
 * One release's address. A tag can go out twice, and running it again on
 * GitHub keeps its run id, so only the time tells the two apart.
 */
export const releaseKey = (deploy: Deploy): string => `${deploy.tag}@${Date.parse(deploy.at)}`;

/** Finds a release by its key, or by its tag alone. Deploys are newest first. */
export const findRelease = (deploys: readonly Deploy[], key: string | undefined): Deploy | undefined =>
  key ? (deploys.find((d) => releaseKey(d) === key) ?? deploys.find((d) => d.tag === key)) : undefined;

/** The run behind a release. Of two tries of one run, the one that ended closest to it. */
export function runOf(runs: readonly CiRun[], deploy: Deploy): CiRun | undefined {
  const gap = (run: CiRun) => Math.abs(Date.parse(run.completedAt ?? "") - Date.parse(deploy.at)) || 0;
  return runs.filter((run) => run.runId === deploy.runId).sort((a, b) => gap(a) - gap(b))[0];
}

/** The good release of the same component before this one: what its commits are counted from. */
export function previousRelease(deploys: readonly Deploy[], deploy: Deploy): Deploy | undefined {
  return deploys.find(
    (d) => d.component === deploy.component && d.status === "success" && d.tag !== deploy.tag && d.at < deploy.at,
  );
}

/** What a product runs now: its API, or its website when it has no API. */
export const liveNow = (production: readonly Deploy[], deploys: readonly Deploy[], lane: Lane): Deploy | undefined => {
  const newest = [...production, ...deploys].filter((d) => d.status === "success" && laneOf(d.component) === lane);
  return newest.find((d) => d.component === lane.id) ?? newest[0];
};

const pad = (n: number) => String(n).padStart(2, "0");
/** YYYY-MM-DD on the reader's own calendar. */
const localDay = (date: Date) => `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;

export interface ShippingDay {
  day: string;
  deploys: Deploy[];
}

/** The last `days` days, oldest first, each with its releases grouped by product. */
export function shippingDays(deploys: readonly Deploy[], days = 14, now = new Date()): ShippingDay[] {
  const byDay = new Map<string, Deploy[]>();
  for (const deploy of deploys) {
    if (!laneOf(deploy.component)) continue;
    const day = localDay(new Date(deploy.at));
    byDay.set(day, [...(byDay.get(day) ?? []), deploy]);
  }
  const rank = (d: Deploy) => LANES.indexOf(laneOf(d.component)!);
  return Array.from({ length: days }, (_, i) => {
    const day = localDay(new Date(now.getFullYear(), now.getMonth(), now.getDate() - (days - 1 - i)));
    return { day, deploys: (byDay.get(day) ?? []).sort((a, b) => rank(a) - rank(b) || a.at.localeCompare(b.at)) };
  });
}

export const runMs = (run: Pick<CiRun, "startedAt" | "completedAt">): number | null =>
  run.startedAt && run.completedAt ? Date.parse(run.completedAt) - Date.parse(run.startedAt) : null;

// ---------- the release, step by step ----------

/** The jobs of a release, in the order they run. */
export const PHASES = [
  { job: "runner", name: "Getting ready" },
  { job: "parse", name: "Reading the tag" },
  { job: "checks", name: "Checks" },
  { job: "publish", name: "Going live" },
] as const;

/** A step shorter than this is left out of the timeline. */
const LISTED_MS = 3_000;

/** GitHub's own names, in words. */
const PLAIN: Record<string, string> = {
  "Wait for container rollout": "Wait for the new container",
  "Blacksmith budget": "Check the CI minutes",
};

const inWords = (label: string) => PLAIN[label] ?? label.replace(/^Post (?:Setup |Run )?/, "Clean up ").replace(/^Setup /, "Set up ");

export interface TimelineStep {
  name: string;
  medianMs: number;
  p90Ms: number;
  /** Where it starts, counting only the listed steps before it. */
  startMs: number;
}

export interface Timeline {
  phases: { job: string; name: string; steps: TimelineStep[] }[];
  totalMs: number;
  /** The quick steps together. */
  hiddenMs: number;
  longest: TimelineStep | null;
}

/** One pipeline's usual steps laid end to end. */
export function timeline(steps: readonly CiStepStat[]): Timeline {
  let at = 0;
  let hiddenMs = 0;
  const phases = PHASES.map(({ job, name }) => ({
    job,
    name,
    steps: steps
      .filter((step) => step.job === job)
      .flatMap((step): TimelineStep[] => {
        if (step.medianMs < LISTED_MS) {
          hiddenMs += step.medianMs;
          return [];
        }
        const listed = { name: inWords(stepLabel(step.step)), medianMs: step.medianMs, p90Ms: step.p90Ms, startMs: at };
        at += step.medianMs;
        return [listed];
      }),
  })).filter((phase) => phase.steps.length > 0);
  const all = phases.flatMap((phase) => phase.steps);
  return {
    phases,
    totalMs: at,
    hiddenMs,
    longest: all.length ? all.reduce((a, b) => (b.medianMs > a.medianMs ? b : a)) : null,
  };
}

// ---------- commits ----------

export interface Commit {
  sha: string;
  /** Its subject without the `feat(scope):` part. */
  text: string;
}

/** The commits that name this component, `feat(payssage): …`, without merges. */
export function commitsFor(component: string, all: readonly { sha: string; message: string }[]): Commit[] {
  return all.flatMap(({ sha, message }) => {
    const { scope, text } = readPullTitle(message.split("\n")[0]);
    return scope?.split(",").some((s) => s.trim() === component) ? [{ sha, text }] : [];
  });
}

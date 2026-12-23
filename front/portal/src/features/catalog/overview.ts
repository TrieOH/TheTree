import type { ApiModel } from "@/features/api-reference/model";
import type { Deploy, PullRequest } from "@/features/delivery/model";
import type { NeonStats } from "@/features/metrics/model";

// What the service page draws, worked out from the payloads.

const DAY = 86_400_000;

/** `feat(payssage): add invoices` → scope `payssage`, text `Add invoices`. */
export function readPullTitle(title: string): { type: string | null; scope: string | null; text: string } {
  const match = /^(\w+)(?:\(([^)]*)\))?!?:\s*(.+)$/.exec(title);
  const text = match ? match[3] : title;
  return { type: match?.[1] ?? null, scope: match?.[2] ?? null, text: text.charAt(0).toUpperCase() + text.slice(1) };
}

/** The newest pull requests merged for a service: its API, website or both. */
export function mergedFor(pulls: readonly PullRequest[], service: string, limit = 5): PullRequest[] {
  return pulls
    .filter((pull) => {
      const { type, scope } = readPullTitle(pull.title);
      return pull.mergedAt && type !== "docs" && (scope === service || scope === `${service}-ui`);
    })
    .sort((a, b) => Date.parse(b.mergedAt!) - Date.parse(a.mergedAt!))
    .slice(0, limit);
}

export interface ReleaseDay {
  /** YYYY-MM-DD, UTC like the rest of the metrics. */
  day: string;
  /** Oldest first. */
  deploys: Deploy[];
}

/** One entry per UTC day over the last `days` days, oldest first. */
export function releaseDays(deploys: readonly Deploy[], days = 30, now = new Date()): ReleaseDay[] {
  const today = Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate());
  return Array.from({ length: days }, (_, i) => {
    const day = new Date(today - (days - 1 - i) * DAY).toISOString().slice(0, 10);
    return { day, deploys: deploys.filter((d) => d.at.startsWith(day)).sort((a, b) => a.at.localeCompare(b.at)) };
  });
}

export interface ApiArea {
  tag: string;
  label: string;
  count: number;
}

const AREA_LABEL: Record<string, string> = {
  apikeys: "API keys",
  authn: "Sign-in",
  oauth: "OAuth",
  oauthproviders: "OAuth providers",
  orgs: "Organizations",
  tos: "Terms of service",
  ws: "Live updates",
};

/** The API's tags as areas, biggest first, named for people. */
export function apiAreas(model: Pick<ApiModel, "tags">): ApiArea[] {
  return model.tags
    .filter((tag) => tag.operations.length > 0)
    .map((tag) => {
      const words = tag.name.replace(/[_-]+/g, " ");
      return {
        tag: tag.name,
        label: AREA_LABEL[tag.name.toLowerCase()] ?? words.charAt(0).toUpperCase() + words.slice(1),
        count: tag.operations.length,
      };
    })
    .sort((a, b) => b.count - a.count);
}

/**
 * The month so far in whole hours, and how many of them add up to the time the
 * database was awake. Any time at all counts as an hour, so it's never hidden.
 */
export function databaseHours(stats: Pick<NeonStats, "activeSeconds" | "suspendedShare">): { total: number; awake: number } | null {
  const { activeSeconds, suspendedShare } = stats;
  if (activeSeconds === null || suspendedShare === null || suspendedShare >= 1 || activeSeconds <= 0) return null;
  const total = Math.max(1, Math.round(activeSeconds / 3600 / (1 - suspendedShare)));
  return { total, awake: Math.min(total, Math.ceil(activeSeconds / 3600)) };
}

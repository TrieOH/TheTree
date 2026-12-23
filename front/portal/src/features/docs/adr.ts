import type { DocMeta } from "./types";

// Helpers for the ADR shape: dates and the links between decisions.

/** "2026-11-05" → "5 Nov 2026"; anything else comes back as given. */
export function formatDate(date: string | undefined, withYear = true): string | undefined {
  if (!date || !/^\d{4}-\d{2}-\d{2}$/.test(date)) return date;
  return new Date(`${date}T00:00:00Z`).toLocaleDateString("en-GB", {
    day: "numeric",
    month: "short",
    year: withYear ? "numeric" : undefined,
    timeZone: "UTC",
  });
}

export type Relation = "supersedes" | "superseded_by" | "amends" | "amended_by";

export const RELATION_LABELS: Record<Relation, string> = {
  superseded_by: "Replaced by",
  supersedes: "Replaces",
  amended_by: "Partly changed by",
  amends: "Changes part of",
};

/** Every relation the ADR declares, in reading order, as [kind, numbers]. */
export function relationsOf(meta: DocMeta): [Relation, string[]][] {
  const out: [Relation, string[]][] = [];
  if (meta.superseded_by) out.push(["superseded_by", [meta.superseded_by]]);
  for (const kind of ["supersedes", "amended_by", "amends"] as const) {
    if (meta[kind]?.length) out.push([kind, meta[kind]!]);
  }
  return out;
}

export function isSuperseded(meta: DocMeta): boolean {
  return Boolean(meta.superseded_by) || meta.status?.toLowerCase().startsWith("superseded") === true;
}

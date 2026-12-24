import type { DocLink } from "./catalog";

export interface DecisionLine {
  /** The number of the decision that was replaced. */
  old: string;
  /** The numbers of the ones that replaced it. */
  by: string[];
  /** Rows it runs between, first to last. */
  top: number;
  bottom: number;
  /** 0 is the lane closest to the list; lines that overlap get different ones. */
  lane: number;
}

/**
 * The lines beside the list of decisions: one per replaced decision, however
 * many replaced it. `docs` is the list as drawn, newest first.
 */
export function decisionLines(docs: readonly Pick<DocLink, "meta">[]): DecisionLine[] {
  const row = new Map(docs.map((doc, i) => [doc.meta.number, i]));
  const by = new Map<string, Set<string>>();
  const link = (old: string | undefined, next: string | undefined) => {
    if (!old || !next || !row.has(old) || !row.has(next)) return;
    by.set(old, (by.get(old) ?? new Set()).add(next));
  };
  for (const { meta } of docs) {
    for (const old of meta.supersedes ?? []) link(old, meta.number);
    link(meta.number, meta.superseded_by);
  }
  const lines = [...by].map(([old, next]) => {
    const rows = [old, ...next].map((number) => row.get(number)!);
    return { old, by: [...next], top: Math.min(...rows), bottom: Math.max(...rows), lane: 0 };
  });
  // Short lines sit closest to the list, so long ones go around them.
  lines.sort((a, b) => a.bottom - a.top - (b.bottom - b.top) || a.top - b.top);
  for (const [i, line] of lines.entries()) {
    const near = lines.slice(0, i).filter((other) => line.top <= other.bottom && other.top <= line.bottom);
    while (near.some((other) => other.lane === line.lane)) line.lane++;
  }
  return lines;
}

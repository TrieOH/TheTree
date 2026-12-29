import type { Page } from "@/shared/lib/paged-query";

export interface Range {
  since?: string;
  until?: string;
}

/**
 * Cuts a range into equal parts, the newest first. `since` is in the range and
 * `until` is not, so every moment falls in exactly one part.
 */
export function splitRange({ since, until }: Range, parts: number): Range[] {
  const from = since ? Date.parse(since) : Number.NaN;
  const to = until ? Date.parse(until) : Number.NaN;
  if (!(to > from)) return [{ since, until }];
  const edge = (index: number) =>
    new Date(from + Math.round(((to - from) * index) / parts)).toISOString();
  return Array.from({ length: parts }, (_, index) => ({
    since: index === parts - 1 ? since : edge(parts - 1 - index),
    until: index === 0 ? until : edge(parts - index),
  }));
}

/**
 * Reads the newest `limit` items. The pages of one range only come one after
 * the other, so the ranges, the newest first, are read side by side.
 */
export async function readNewest<T>(
  ranges: readonly Range[],
  limit: number,
  read: (range: Range, cursor?: string) => Promise<Page<T>>,
): Promise<{ items: T[]; complete: boolean }> {
  const parts = await Promise.all(
    ranges.map(async (range) => {
      const items: T[] = [];
      let cursor: string | undefined;
      do {
        const page = await read(range, cursor);
        items.push(...page.items);
        cursor = page.next_cursor ?? undefined;
      } while (cursor && items.length < limit);
      return { items, complete: !cursor };
    }),
  );
  // What is older than a cut would leave a hole in between.
  const cut = parts.findIndex((part) => !part.complete);
  const items = (cut < 0 ? parts : parts.slice(0, cut + 1)).flatMap(
    (part) => part.items,
  );
  return {
    items: items.slice(0, limit),
    complete: cut < 0 && items.length <= limit,
  };
}

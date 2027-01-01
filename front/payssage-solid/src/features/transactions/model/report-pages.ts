import type { Page } from "@trieoh/front-core-solid";

export interface Range {
  since?: string;
  until?: string;
}

/** Keep the cursor at the page boundary so a continuation never skips payments. */
export async function readBatch<T>(
  read: (cursor?: string) => Promise<Page<T>>,
  cursor?: string,
  signal?: AbortSignal,
) {
  const items: T[] = [];
  const seen = new Set<string>();
  for (let page = 0; page < 5; page++) {
    signal?.throwIfAborted();
    if (cursor) seen.add(cursor);
    const result = await read(cursor);
    items.push(...result.items);
    cursor = result.next_cursor ?? undefined;
    if (!cursor) break;
    if (seen.has(cursor)) throw new Error("Cursor de pagamentos repetido.");
  }
  return { items, cursor };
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

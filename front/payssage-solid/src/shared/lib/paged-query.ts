import { useQuery, useQueryClient } from "@trieoh/front-core-solid";
import { createMemo, createSignal } from "solid-js";
import { prefetchQuery, type QueryOptions } from "./route-data";

type OptionsOf<T> = Omit<
  Exclude<Parameters<typeof useQuery<T, Error>>[0], () => unknown>,
  "select"
>;

export interface Page<T> {
  items: T[];
  next_cursor: string | null;
}

/**
 * A list read one page at a time. The page on screen stays there until the next
 * one arrives, and any change in what `options` asks for goes back to the first.
 */
export function usePagedQuery<T>(
  options: (cursor?: string) => OptionsOf<Page<T>>,
) {
  const client = useQueryClient();
  const list = createMemo(() => JSON.stringify(options().queryKey));
  const [opened, setOpened] = createSignal({ list: "", cursors: [] as string[] });
  const cursors = () => (opened().list === list() ? opened().cursors : []);
  const open = (next: string[]) => setOpened({ list: list(), cursors: next });
  const query = useQuery(() => ({
    placeholderData: (previous: Page<T> | undefined) => previous,
    ...options(cursors().at(-1)),
  }));
  const nextCursor = () =>
    query().isPlaceholderData ? null : query().data?.next_cursor;
  return {
    query,
    items: () => query().data?.items ?? [],
    /** What is on screen is about to be replaced. */
    turning: () => query().isPlaceholderData,
    page: () => cursors().length + 1,
    hasNext: () => Boolean(nextCursor()),
    next: () => {
      const cursor = nextCursor();
      if (cursor) open([...cursors(), cursor]);
    },
    previous: () => open(cursors().slice(0, -1)),
    /** For when the person is about to ask for the next page. */
    warmNext: () => {
      const cursor = nextCursor();
      // The cache takes any item type, which `T` does not say.
      if (cursor)
        void prefetchQuery(client, options(cursor) as unknown as QueryOptions);
    },
  };
}
export type PagedQuery = Omit<
  ReturnType<typeof usePagedQuery<unknown>>,
  "query" | "items"
>;

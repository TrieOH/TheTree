import type { QueryClient } from "@trieoh/front-core-solid";

type Item = { id: string };
export type Edit<T> = (items: T[]) => T[];

/** The item in its place, or at the end when it is new. */
export const put =
  <T extends Item>(item: T): Edit<T> =>
  (items) =>
    items.some(({ id }) => id === item.id)
      ? items.map((old) => (old.id === item.id ? item : old))
      : [...items, item];
export const patch =
  <T extends Item>(id: string, change: Partial<NoInfer<T>>): Edit<T> =>
  (items) =>
    items.map((item) => (item.id === id ? { ...item, ...change } : item));
export const without =
  <T extends Item>(id: string): Edit<T> =>
  (items) =>
    items.filter((item) => item.id !== id);

/** The API lists some things in any order, which changes when one is saved. */
export const oldestFirst = <T extends { created_at: string }>(
  items: readonly T[],
) => items.toSorted((a, b) => Date.parse(a.created_at) - Date.parse(b.created_at));

/**
 * Changes a list that is already here with what the API just answered, so nobody
 * asks for it again. One that nobody opened yet is left to be asked for.
 */
export async function editList<T>(
  client: QueryClient,
  queryKey: readonly unknown[],
  edit: Edit<T>,
) {
  if (!client.getQueryData(queryKey)) return;
  // One on its way could bring back what was there before.
  await client.cancelQueries({ queryKey, exact: true });
  client.setQueryData<T[]>(queryKey, (items) => items && edit(items));
}

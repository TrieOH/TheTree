// What `change` does to a list that is already here.
type Item = { id: string };
type Edit<T> = (items: T[]) => T[];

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
) =>
  items.toSorted((a, b) => Date.parse(a.created_at) - Date.parse(b.created_at));

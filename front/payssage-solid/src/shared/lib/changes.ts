/** The fields of `next` that are not as they were saved, or nothing. */
export function changesTo<T extends object>(
  saved: T,
  next: T,
): Partial<T> | undefined {
  const names = Object.keys(next) as (keyof T)[];
  const changed = names.filter((name) => next[name] !== saved[name]);
  if (!changed.length) return undefined;
  const changes: Partial<T> = {};
  for (const name of changed) changes[name] = next[name];
  return changes;
}

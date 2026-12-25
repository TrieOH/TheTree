const pad = (n: number) => String(n).padStart(2, "0");

/** YYYY-MM-DD on the reader's own calendar. */
export const localDay = (date: Date): string => `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;

export interface DayStack<T> {
  /** YYYY-MM-DD */
  day: string;
  items: T[];
}

/** The last `count` days, oldest first, quiet ones included, each with what happened on it. */
export function stackByDay<T>(
  items: readonly T[],
  when: (item: T) => string,
  { count = 14, now = new Date(), order = () => 0 }: { count?: number; now?: Date; order?: (a: T, b: T) => number } = {},
): DayStack<T>[] {
  const byDay = new Map<string, T[]>();
  for (const item of items) {
    const day = localDay(new Date(when(item)));
    byDay.set(day, [...(byDay.get(day) ?? []), item]);
  }
  return Array.from({ length: count }, (_, i) => {
    const day = localDay(new Date(now.getFullYear(), now.getMonth(), now.getDate() - (count - 1 - i)));
    return { day, items: (byDay.get(day) ?? []).sort((a, b) => order(a, b) || when(a).localeCompare(when(b))) };
  });
}

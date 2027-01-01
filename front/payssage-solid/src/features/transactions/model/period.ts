import type { DateRange } from "@trieoh/ui-solid";

const lengths = { "7d": 7, "30d": 30, "90d": 90 } as const;
export type PeriodKey = keyof typeof lengths | "all" | "custom";

export interface PeriodSearch {
  period?: PeriodKey;
  from?: string;
  to?: string;
}
/** Whole days, both included. Neither is set for all the time there is. */
export interface Period extends DateRange {
  key: PeriodKey;
}

export const periodLabels: Record<Exclude<PeriodKey, "custom">, string> = {
  "7d": "7 dias",
  "30d": "30 dias",
  "90d": "90 dias",
  all: "Tudo",
};

export function addDays(date: Date, days: number) {
  const next = new Date(date);
  next.setHours(0, 0, 0, 0);
  next.setDate(next.getDate() + days);
  return next;
}

/** "2026-12-31" is that day here, not in UTC. */
function readDay(text?: string) {
  const [, year, month, day] = /^(\d{4})-(\d\d)-(\d\d)$/.exec(text ?? "") ?? [];
  if (!year) return null;
  const date = new Date(+year, +month - 1, +day);
  return date.getMonth() === +month - 1 ? date : null;
}
const writeDay = (date: Date) =>
  [
    date.getFullYear(),
    String(date.getMonth() + 1).padStart(2, "0"),
    String(date.getDate()).padStart(2, "0"),
  ].join("-");

export function readPeriod(search: PeriodSearch, now = new Date()): Period {
  let key = search.period ?? "30d";
  if (key === "all") return { key, from: null, to: null };
  if (key === "custom") {
    const from = readDay(search.from);
    const to = readDay(search.to) ?? from;
    if (from && to)
      return to < from ? { key, from: to, to: from } : { key, from, to };
    key = "30d";
  }
  return { key, from: addDays(now, 1 - lengths[key]), to: addDays(now, 0) };
}

/** What goes in the URL. The default leaves nothing there. */
export function writePeriod(
  key: Exclude<PeriodKey, "custom"> | DateRange,
): PeriodSearch {
  const none = { period: undefined, from: undefined, to: undefined };
  if (typeof key === "string")
    return key === "30d" ? none : { ...none, period: key };
  if (!key.from) return none;
  return {
    period: "custom",
    from: writeDay(key.from),
    to: writeDay(key.to ?? key.from),
  };
}

const dayCount = (from: Date, to: Date) =>
  Math.round((addDays(to, 0).getTime() - addDays(from, 0).getTime()) / 864e5) +
  1;

/** The same number of days right before it, to compare with. */
export function periodBefore({ from, to }: DateRange): DateRange {
  if (!from) return { from: null, to: null };
  const days = dayCount(from, to ?? from);
  return { from: addDays(from, -days), to: addDays(from, -1) };
}

/** Short enough for a button. The year only shows when it isn't this one. */
export function periodText(period: Period, now = new Date()) {
  if (period.key === "all") return "Todo o período";
  if (period.key !== "custom") return `Últimos ${lengths[period.key]} dias`;
  if (!period.from) return "";
  const days = [period.from, period.to ?? period.from];
  const thisYear = days.every((day) => day.getFullYear() === now.getFullYear());
  const format = new Intl.DateTimeFormat("pt-BR", {
    day: "2-digit",
    month: "2-digit",
    year: thisYear ? undefined : "2-digit",
  });
  return [...new Set(days.map((day) => format.format(day)))].join(" a ");
}

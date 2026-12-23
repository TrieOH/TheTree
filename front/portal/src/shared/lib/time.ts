// Times as the reader's own clock shows them.

const clock = new Intl.DateTimeFormat("en-GB", { hour: "2-digit", minute: "2-digit" });
const day = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short" });
const utcDay = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", timeZone: "UTC" });

/** `21:24`, or `21h` for a whole hour. */
export function formatClock(date: Date, unit: "hour" | "minute" = "minute"): string {
  return unit === "hour" ? `${date.getHours()}h` : clock.format(date);
}

/** `22 Dec`, on the reader's calendar. */
export const formatDate = (date: Date): string => day.format(date);

/** `22 Dec` for a YYYY-MM-DD that is already a day, whatever the reader's timezone. */
export const formatIsoDay = (iso: string): string => utcDay.format(new Date(`${iso}T00:00:00Z`));

/** `12 min`, `5 h`, `3 days`: how long people took, roughly. */
export function formatSpan(ms: number): string {
  const minutes = ms / 60_000;
  if (minutes < 60) return `${Math.max(1, Math.round(minutes))} min`;
  if (minutes < 48 * 60) return `${Math.round(minutes / 60)} h`;
  return `${Math.round(minutes / 1440)} days`;
}

/** `3 min 30 s`, `62 ms`, `7.8 s`: a duration at the precision people care about. */
export function formatDurationMs(ms: number): string {
  if (ms < 1) return "under 1 ms";
  if (ms < 1000) return `${Math.round(ms)} ms`;
  if (ms < 60_000) return `${Number((ms / 1000).toFixed(1))} s`;
  const seconds = Math.round(ms / 1000);
  const rest = seconds % 60;
  return `${Math.floor(seconds / 60)} min${rest ? ` ${rest} s` : ""}`;
}

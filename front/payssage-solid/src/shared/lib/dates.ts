const dateTime = new Intl.DateTimeFormat("pt-BR", {
  dateStyle: "short",
  timeStyle: "short",
});
const date = new Intl.DateTimeFormat("pt-BR", { dateStyle: "short" });

export const dateTimeText = (iso: string) => dateTime.format(new Date(iso));
export const dateText = (iso: string) => date.format(new Date(iso));

const relative = new Intl.RelativeTimeFormat("pt-BR", { numeric: "auto" });
/** "há 3 horas", and the date itself once that says more. */
export function agoText(iso: string, now = Date.now()) {
  const minutes = Math.round((Date.parse(iso) - now) / 6e4);
  if (Math.abs(minutes) < 60) return relative.format(minutes, "minute");
  const hours = Math.round(minutes / 60);
  if (Math.abs(hours) < 24) return relative.format(hours, "hour");
  const days = Math.round(hours / 24);
  return Math.abs(days) < 30 ? relative.format(days, "day") : dateText(iso);
}

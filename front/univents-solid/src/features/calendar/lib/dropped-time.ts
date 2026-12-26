import { isSameDay } from "./date";

type Slot = { hour: number; minute: number } | undefined;
type TimeRange = { starts_at: string; ends_at: string };

export function droppedTime(day: Date, slot: Slot): TimeRange;
export function droppedTime(
  day: Date,
  slot: Slot,
  previous: TimeRange,
): TimeRange | null;
export function droppedTime(day: Date, slot: Slot, previous?: TimeRange) {
  const start = new Date(day);
  const original = previous && new Date(previous.starts_at);
  start.setHours(
    slot?.hour ?? original?.getHours() ?? 9,
    slot?.minute ?? original?.getMinutes() ?? 0,
    0,
    0,
  );

  let duration = 60 * 60_000;
  if (previous && original) {
    if (
      slot ? start.getTime() === original.getTime() : isSameDay(start, original)
    )
      return null;
    const minimumMinutes = slot ? 15 : 30;
    duration = Math.max(
      Date.parse(previous.ends_at) - original.getTime(),
      minimumMinutes * 60_000,
    );
  }
  return {
    starts_at: start.toISOString(),
    ends_at: new Date(start.getTime() + duration).toISOString(),
  };
}

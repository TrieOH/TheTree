import { expect, it } from "vitest";
import { droppedTime } from "@/features/calendar/lib/dropped-time";

const day = new Date(2026, 3, 20);
const slot = { hour: 11, minute: 15 };
const iso = (date: number, hour: number, minute = 0) =>
  new Date(2026, 3, date, hour, minute).toISOString();
const previous = { starts_at: iso(19, 11, 15), ends_at: iso(19, 11, 20) };

it("creates a one-hour occurrence at 9am or at the selected time", () => {
  expect(droppedTime(day, undefined)).toEqual({
    starts_at: iso(20, 9),
    ends_at: iso(20, 10),
  });
  expect(droppedTime(day, slot)).toEqual({
    starts_at: iso(20, 11, 15),
    ends_at: iso(20, 12, 15),
  });
  expect(day.getHours()).toBe(0);
});

it("preserves the original time on day drops and respects both minimum durations", () => {
  expect(droppedTime(day, undefined, previous)).toEqual({
    starts_at: iso(20, 11, 15),
    ends_at: iso(20, 11, 45),
  });
  expect(droppedTime(day, { hour: 14, minute: 0 }, previous)).toEqual({
    starts_at: iso(20, 14),
    ends_at: iso(20, 14, 15),
  });
});

it("skips drops onto the same day or the same slot", () => {
  const same = new Date(previous.starts_at);
  expect(droppedTime(same, undefined, previous)).toBeNull();
  expect(droppedTime(same, slot, previous)).toBeNull();
});

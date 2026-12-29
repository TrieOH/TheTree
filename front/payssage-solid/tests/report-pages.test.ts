import { expect, test } from "bun:test";
import {
  readNewest,
  splitRange,
  type Range,
} from "../src/features/transactions/model/report-pages";

const since = "2026-10-30T03:00:00.000Z";
const until = "2026-12-29T03:00:00.000Z";
const day = 86_400_000;

test("as partes cobrem o período inteiro, sem buraco nem repetição", () => {
  const parts = splitRange({ since, until }, 4);
  expect(parts).toHaveLength(4);
  expect(parts[0]?.until).toBe(until);
  expect(parts[3]?.since).toBe(since);
  for (const [index, part] of parts.slice(1).entries())
    expect(part.until).toBe(parts[index]?.since as string);
});

test("sem começo, fim ou duração o período não é dividido", () => {
  expect(splitRange({}, 4)).toEqual([{ since: undefined, until: undefined }]);
  expect(splitRange({ since }, 4)).toHaveLength(1);
  expect(splitRange({ since, until: since }, 4)).toHaveLength(1);
});

/** Answers like the API: newest first, `since` in, `until` out. */
function api(times: number[], size: number) {
  const newest = times.toSorted((a, b) => b - a);
  return async (range: Range, cursor?: string) => {
    const found = newest.filter(
      (time) =>
        time >= Date.parse(range.since ?? "") &&
        time < Date.parse(range.until ?? ""),
    );
    const start = Number(cursor ?? 0);
    const end = start + size;
    return {
      items: found.slice(start, end),
      next_cursor: end < found.length ? String(end) : null,
    };
  };
}
const daily = Array.from({ length: 60 }, (_, i) => Date.parse(since) + i * day);

test("lido em partes, o relatório é igual ao lido de uma vez", async () => {
  const read = api(daily, 4);
  const whole = await readNewest([{ since, until }], 1_000, read);
  const split = await readNewest(splitRange({ since, until }, 4), 1_000, read);
  expect(split).toEqual(whole);
  expect(split.items).toEqual(daily.toReversed());
  expect(split.complete).toBe(true);
});

test("acima do limite ficam os mais novos, sem buraco no meio", async () => {
  // The newest part alone is over the limit, and older ones have items too.
  const busy = Array.from({ length: 30 }, (_, i) => Date.parse(until) - 1 - i);
  const all = [...daily, ...busy];
  const { items, complete } = await readNewest(
    splitRange({ since, until }, 4),
    20,
    api(all, 7),
  );
  expect(complete).toBe(false);
  expect(items).toEqual(all.toSorted((a, b) => b - a).slice(0, 20));

  const over = await readNewest(splitRange({ since, until }, 4), 40, api(daily, 7));
  expect(over.complete).toBe(false);
  expect(over.items).toEqual(daily.toReversed().slice(0, 40));
});

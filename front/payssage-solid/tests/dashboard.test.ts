import { expect, test } from "bun:test";
import {
  defaults,
  presets,
  move,
  dashboard,
  serialize,
  blockWidth,
  readLayout,
} from "../src/features/overview/model/dashboard";

test("keeps the saved order and ignores duplicate or obsolete blocks", () => {
  expect(readLayout("methods,unknown,status,methods")).toEqual([
    "methods",
    "status",
  ]);
  for (const value of [null, "", "constructor,old"])
    expect(readLayout(value)).toEqual(defaults);
});
test("reorders without changing the saved layout", () => {
  const original = defaults.slice();
  const next = move(defaults, "summary", 4);
  expect(next[4]).toBe("summary");
  expect(move(next, "summary", 0)).toEqual(original);
  expect(move(next, "summary", 5)).toEqual(next);
  expect(defaults).toEqual(original);
});
test("keeps old layouts and only expands visible charts", () => {
  expect(dashboard("methods,status")).toEqual({
    layout: ["methods", "status"],
    wide: [],
  });
  const custom = dashboard("methods,status,recent:status,recent,volume");
  expect(custom.wide).toEqual(["status"]);
  expect(dashboard(serialize(custom))).toEqual(custom);
  expect(blockWidth("status", custom.wide)).toBe("basis-full");
  expect(blockWidth("methods", custom.wide)).toContain("lg:");
});
test("preserves the analysis panels after a drag and a reload", () => {
  const layout = move(presets.Análise, "refusals", 0);
  const saved = serialize({ layout, wide: ["hours"] });
  expect(dashboard(saved)).toEqual({
    layout: ["refusals", "hours", "outcome", "status"],
    wide: ["hours"],
  });
  expect(presets.Análise[0]).toBe("hours");
});

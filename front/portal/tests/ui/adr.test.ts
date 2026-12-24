import { describe, expect, it } from "vitest";
import { formatDate, isSuperseded, relationsOf } from "../../src/features/docs/adr";
import { decisionByNumber, docsIn } from "../../src/features/docs/catalog";
import { decisionLines } from "../../src/features/docs/decision-lines";
import type { DocMeta } from "../../src/features/docs/types";

describe("ADR helpers", () => {
  it("formats dates without shifting the day", () => {
    expect(formatDate("2026-11-05")).toBe("5 Nov 2026");
    expect(formatDate("2026-11-05", false)).toBe("5 Nov");
    expect(formatDate("soon")).toBe("soon");
  });

  it("lists relations with the replacement first", () => {
    expect(relationsOf({ superseded_by: "ADR-0011", amends: ["ADR-0003"] })).toEqual([
      ["superseded_by", ["ADR-0011"]],
      ["amends", ["ADR-0003"]],
    ]);
    expect(isSuperseded({ superseded_by: "ADR-0011" })).toBe(true);
    expect(isSuperseded({ status: "accepted" })).toBe(false);
  });

  it("finds a decision by its number", () => {
    expect(decisionByNumber("ADR-0011")?.slug).toBe("adr-0011");
    expect(decisionByNumber("ADR-9999")).toBeUndefined();
  });
});

describe("decisionLines", () => {
  const doc = (number: string, meta: DocMeta = {}) => ({ meta: { number, ...meta } });

  it("draws one line per replaced decision, however it was declared", () => {
    const lines = decisionLines([
      doc("4", { supersedes: ["1"] }),
      doc("3", { supersedes: ["1", "gone"] }),
      doc("2", { superseded_by: "4" }),
      doc("1", { superseded_by: "4" }),
    ]);
    expect(lines.map((l) => [l.old, l.by.toSorted(), l.top, l.bottom])).toEqual([
      ["2", ["4"], 0, 2],
      ["1", ["3", "4"], 0, 3],
    ]);
  });

  it("gives lines that pass each other their own lane, and reuses lanes that are free", () => {
    const lines = decisionLines([
      doc("6", { supersedes: ["5"] }),
      doc("5"),
      doc("4", { supersedes: ["3"] }),
      doc("3"),
      doc("2", { supersedes: ["1"] }),
      doc("1"),
    ]);
    expect(lines.map((l) => l.lane)).toEqual([0, 0, 0]);
    const crossing = decisionLines([doc("4", { supersedes: ["2"] }), doc("3", { supersedes: ["1"] }), doc("2"), doc("1")]);
    expect(crossing.map((l) => l.lane)).toEqual([0, 1]);
  });

  it("only joins decisions that are in the repo", () => {
    const docs = docsIn("decisions");
    for (const line of decisionLines(docs)) {
      expect(isSuperseded(docs[line.bottom].meta) || isSuperseded(docs[line.top].meta)).toBe(true);
    }
  });
});

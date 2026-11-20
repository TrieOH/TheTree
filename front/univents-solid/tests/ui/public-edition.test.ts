import { describe, expect, it } from "vitest";
import { selectPublicEdition } from "../../src/features/editions/model/public-edition";

const editions = [
  { id: "future", starts_at: "2027-01-01", ends_at: "2027-01-03" },
  { id: "older", starts_at: "2024-01-01", ends_at: "2024-01-03" },
  { id: "current", starts_at: "2026-11-19", ends_at: "2026-11-22" },
  { id: "past", starts_at: "2025-01-01", ends_at: "2025-01-03" },
];

describe("public edition navigation", () => {
  it("opens an explicit past or future edition even while another is running", () => {
    const now = Date.parse("2026-11-20");
    expect(selectPublicEdition(editions, "older", now)?.id).toBe("older");
    expect(selectPublicEdition(editions, "future", now)?.id).toBe("future");
  });

  it("never silently substitutes another edition for an unavailable selection", () => {
    expect(selectPublicEdition(editions, "missing")).toBeUndefined();
    expect(selectPublicEdition([], "past")).toBeUndefined();
  });

  it("defaults to running, then nearest upcoming, then most recent, regardless of API order", () => {
    expect(selectPublicEdition(editions, undefined, Date.parse("2026-11-20"))?.id).toBe("current");
    expect(selectPublicEdition(editions, undefined, Date.parse("2025-06-01"))?.id).toBe("current");
    expect(selectPublicEdition(editions, undefined, Date.parse("2028-01-01"))?.id).toBe("future");
    expect(selectPublicEdition([], undefined)).toBeUndefined();
  });
});

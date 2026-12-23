import { describe, expect, it } from "vitest";
import { NEEDS, SECRETS, connectedTo } from "@/features/catalog/map";
import { apiAreas, databaseHours, mergedFor, readPullTitle, releaseDays } from "@/features/catalog/overview";
import { SERVICES } from "@/features/catalog/services";
import type { Deploy, PullRequest } from "@/features/delivery/model";

const pull = (number: number, title: string, mergedAt: string | null) => ({ number, title, mergedAt }) as PullRequest;
const deploy = (at: string) => ({ at }) as Deploy;
const ids = SERVICES.map((s) => s.id);

describe("readPullTitle", () => {
  it.each([
    ["feat(payssage): add invoices", { type: "feat", scope: "payssage", text: "Add invoices" }],
    ["fix(univents-ui)!: stop the loop", { type: "fix", scope: "univents-ui", text: "Stop the loop" }],
    ["chore: tidy", { type: "chore", scope: null, text: "Tidy" }],
    ["Merge everything", { type: null, scope: null, text: "Merge everything" }],
  ])("reads %s", (title, expected) => expect(readPullTitle(title)).toEqual(expected));
});

describe("mergedFor", () => {
  it("keeps the service's own merged work, newest first", () => {
    const pulls = [
      pull(1, "feat(payssage): one", "2026-12-01T00:00:00Z"),
      pull(2, "fix(payssage-ui): two", "2026-12-03T00:00:00Z"),
      pull(3, "feat(univents): other service", "2026-12-04T00:00:00Z"),
      pull(4, "feat(payssage): still open", null),
      pull(5, "docs(payssage): only words", "2026-12-05T00:00:00Z"),
    ];
    expect(mergedFor(pulls, "payssage").map((p) => p.number)).toEqual([2, 1]);
    expect(mergedFor(pulls, "payssage", 1).map((p) => p.number)).toEqual([2]);
  });
});

describe("releaseDays", () => {
  it("has a day for every day, quiet ones too, in UTC", () => {
    const now = new Date("2026-12-23T01:00:00Z");
    const days = releaseDays([deploy("2026-12-23T00:30:00Z"), deploy("2026-12-21T23:59:00Z"), deploy("2026-12-21T08:00:00Z")], 3, now);
    expect(days.map((d) => [d.day, d.deploys.length])).toEqual([
      ["2026-12-21", 2],
      ["2026-12-22", 0],
      ["2026-12-23", 1],
    ]);
    expect(days[0].deploys[0].at).toBe("2026-12-21T08:00:00Z");
  });
});

describe("apiAreas", () => {
  it("names tags for people, biggest first, and drops empty ones", () => {
    const tag = (name: string, count: number) => ({ name, operations: Array.from({ length: count }) });
    const areas = apiAreas({ tags: [tag("authn", 2), tag("payment_intents", 5), tag("empty", 0)] } as never);
    expect(areas).toEqual([
      { tag: "payment_intents", label: "Payment intents", count: 5 },
      { tag: "authn", label: "Sign-in", count: 2 },
    ]);
  });
});

describe("databaseHours", () => {
  it("turns Neon's numbers into the hours of the month so far", () => {
    // Awake 7.5 h, asleep 98.5% of the time: 500 hours in all.
    expect(databaseHours({ activeSeconds: 7.5 * 3600, suspendedShare: 0.985 })).toEqual({ total: 500, awake: 8 });
    expect(databaseHours({ activeSeconds: 60, suspendedShare: 0.9999 })).toMatchObject({ awake: 1 });
  });

  it("draws nothing it can't know", () => {
    expect(databaseHours({ activeSeconds: null, suspendedShare: 0.9 })).toBeNull();
    expect(databaseHours({ activeSeconds: 0, suspendedShare: 1 })).toBeNull();
  });
});

describe("the map", () => {
  it("only draws services that exist", () => {
    for (const need of NEEDS) expect(ids).toEqual(expect.arrayContaining([need.from, need.to]));
  });

  it("lights up both ends of a service's lines, and everyone for WSPR", () => {
    expect(connectedTo("payssage", ids)).toEqual(new Set(["payssage", "univents", "identityx", "wspr"]));
    expect(connectedTo("informd", ids)).toEqual(new Set(["informd", "identityx", "wspr"]));
    expect(connectedTo(SECRETS.to, ids)).toEqual(new Set(ids));
  });
});

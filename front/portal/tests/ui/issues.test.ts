import { describe, expect, it } from "vitest";
import type { Issue } from "@/features/issues/model";
import { issueNotes, openFor, ownerOf, ownersIn } from "@/features/issues/stats";
import { stackByDay } from "@/shared/charts/days";
import { formatSpan } from "@/shared/lib/time";

const issue = (more: Partial<Issue>): Issue => ({
  id: "1",
  identifier: "TRI-1",
  title: "Something",
  state: "Backlog",
  stateType: "backlog",
  priority: 2,
  estimate: null,
  assignee: null,
  labels: [],
  project: null,
  service: null,
  url: null,
  cycleId: null,
  createdAt: "2026-12-20T10:00:00Z",
  completedAt: null,
  ...more,
});

describe("owners", () => {
  it("lists products in their order, then other projects, then none", () => {
    const issues = [
      issue({}),
      issue({ project: "Infra" }),
      issue({ project: "Univents", service: "univents" }),
      issue({ project: "IdentityX", service: "identityx" }),
      issue({ project: "Infra" }),
    ];
    expect(ownersIn(issues).map((o) => o.name)).toEqual(["IdentityX", "Univents", "Infra", "No project"]);
    expect(ownerOf(issues[2]).color).toBe("var(--svc-univents)");
  });
});

describe("issueNotes", () => {
  it("says only what's worth saying", () => {
    expect(issueNotes(issue({ project: "Infra" }))).toBe("Infra");
    expect(
      issueNotes(issue({ service: "payssage", labels: ["Bug"], stateType: "started", state: "In Review", assignee: "Ana Lima" })),
    ).toBe("Payssage, bug, in review, Ana");
  });
});

describe("time open", () => {
  it("counts from opening to closing", () => {
    expect(openFor(issue({}))).toBeNull();
    expect(formatSpan(openFor(issue({ completedAt: "2026-12-20T10:00:20Z" }))!)).toBe("1 min");
    expect(formatSpan(openFor(issue({ completedAt: "2026-12-21T16:00:00Z" }))!)).toBe("30 h");
    expect(formatSpan(openFor(issue({ completedAt: "2026-12-25T10:00:00Z" }))!)).toBe("5 days");
  });
});

describe("stackByDay", () => {
  it("drops what is older than the first day", () => {
    const days = stackByDay(["2026-12-20T12:00:00", "2026-12-22T12:00:00"], (at) => at, { count: 2, now: new Date("2026-12-23T08:00:00") });
    expect(days).toEqual([
      { day: "2026-12-22", items: ["2026-12-22T12:00:00"] },
      { day: "2026-12-23", items: [] },
    ]);
  });
});

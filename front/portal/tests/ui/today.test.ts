import { describe, expect, it } from "vitest";
import type { DeliveryPayload, Deploy, PullRequest } from "@/features/delivery/model";
import type { Issue, IssuesPayload } from "@/features/issues/model";
import type { MetricsPayload } from "@/features/metrics/model";
import { happenings, needsALook } from "@/features/today/model";
import { arcPath } from "@/shared/charts/arc";

const now = new Date("2026-12-23T18:00:00");

const deploy = (tag: string, at: string, status: Deploy["status"] = "success"): Deploy => ({
  component: tag.slice(0, tag.lastIndexOf("/")),
  tag,
  sha: "a",
  actor: "Ana",
  status,
  at,
  runId: null,
});
const pull = (number: number, title: string, more: Partial<PullRequest>): PullRequest => ({
  number,
  title,
  author: "Ana",
  state: "open",
  draft: false,
  reviewState: null,
  openedAt: "2026-12-10T10:00:00",
  mergedAt: null,
  ...more,
});
const delivery = (more: Partial<DeliveryPayload>): DeliveryPayload => ({
  production: [],
  deploys: [],
  pulls: [],
  runs: [],
  tags: [],
  ci: { runs: [], steps: [], metrics: [] },
  ...more,
});
const metrics = (more: Partial<MetricsPayload>): MetricsPayload => ({
  cycle: { start: "2026-11-24T00:00:00Z", end: "2026-12-24T00:00:00Z" },
  services: [],
  usage: [],
  workers: [],
  neon: [],
  coldStarts: [],
  endpoints: [],
  problems: [],
  syncedAt: "2026-12-23T17:00:00Z",
  ...more,
});

describe("needsALook", () => {
  it("says nothing when nothing is off, or nothing loaded", () => {
    expect(needsALook(metrics({}), delivery({}), now)).toEqual([]);
    expect(needsALook(null, null, now)).toEqual([]);
  });

  it("leads each thing to the page that explains it, serious ones first", () => {
    const failed = deploy("informd/v0.2.0", "2026-12-23T12:00:00", "failure");
    const looks = needsALook(
      metrics({
        endpoints: [{ service: "identityx", method: "POST", route: "/projects", requests: 3, p95Ms: 7_800 }],
        usage: [{ resource: "workers_requests", used: 9_500_000, included: 10_000_000 }],
      }),
      delivery({ production: [failed], deploys: [failed] }),
      now,
    );
    expect(looks.map((l) => [l.service, l.target])).toEqual([
      ["informd", { to: "/shipping", search: { release: "informd/v0.2.0" } }],
      [null, { to: "/usage" }],
      ["identityx", { to: "/services/identityx" }],
    ]);
  });

  it("puts many waiting pull requests in one line, and a single one in its own", () => {
    const pulls = [1, 2, 3].map((n) => pull(n, "feat(wspr): wait", {}));
    expect(needsALook(null, delivery({ pulls }), now).map((l) => l.text)).toEqual([
      "3 pull requests have waited more than 2 days for a review.",
    ]);
    expect(needsALook(null, delivery({ pulls: pulls.slice(2) }), now)[0].text).toContain("#3");
  });
});

describe("happenings", () => {
  const issue = {
    id: "i",
    identifier: "TRI-9",
    title: "Broken",
    service: "univents",
    project: "Univents",
    url: "https://linear.app/x",
    createdAt: "2026-12-22T09:00:00",
    completedAt: "2026-12-23T09:00:00",
  } as Issue;

  it("mixes every source by time, and leaves quiet work and old things out", () => {
    const found = happenings(
      {
        delivery: delivery({
          deploys: [deploy("portal-ui/v1.0.0", "2026-12-23T08:00:00"), deploy("probe/v1.0.0", "2026-12-23T08:30:00"), deploy("wspr/v0.1.0", "2026-12-01T08:00:00")],
          pulls: [
            pull(7, "feat(univents-ui): new page", { state: "merged", mergedAt: "2026-12-23T10:00:00" }),
            pull(8, "docs(root): words", { state: "merged", mergedAt: "2026-12-23T11:00:00" }),
          ],
        }),
        issues: { issues: [issue] } as unknown as IssuesPayload,
        metrics: metrics({ coldStarts: [{ service: "informd", day: "2026-12-23", count: 4, failed: 2, p50Ms: 1, p95Ms: 1 }] }),
      },
      7,
      now,
    );
    expect(found.map((h) => [h.day.slice(8), h.title, h.service])).toEqual([
      ["23", "New page", "univents"],
      ["23", "Broken", "univents"],
      ["23", "Portal v1.0.0 is live", "portal"],
      ["23", "Informd failed to wake up 2 times", "informd"],
      ["22", "Broken", "univents"],
    ]);
    expect(found.map((h) => h.kind)).toEqual(["merged", "closed", "released", "failed", "opened"]);
  });
});

describe("arcPath", () => {
  it("starts at the top and goes clockwise", () => {
    expect(arcPath(100, 50, 0, 0.25)).toBe("M100.0 50.0A50 50 0 0 1 150.0 100.0");
    expect(arcPath(100, 50, 0, 0.75)).toContain(" 0 1 1 ");
  });
});

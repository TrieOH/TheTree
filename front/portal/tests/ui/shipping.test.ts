import { describe, expect, it } from "vitest";
import type { CiRun, CiStepStat, Deploy } from "@/features/delivery/model";
import {
  commitsFor,
  componentName,
  findRelease,
  laneOf,
  liveNow,
  previousRelease,
  releaseKey,
  runOf,
  shippingDays,
  timeline,
} from "@/features/delivery/shipping";

const deploy = (tag: string, at: string, more: Partial<Deploy> = {}): Deploy => ({
  component: tag.slice(0, tag.lastIndexOf("/")),
  tag,
  sha: "a".repeat(40),
  actor: "someone",
  status: "success",
  at,
  runId: 1,
  ...more,
});

describe("lanes", () => {
  it("puts an API and its website together, and leaves the rest out", () => {
    expect(laneOf("identityx")?.id).toBe("identityx");
    expect(laneOf("identityx-ui")?.id).toBe("identityx");
    expect(laneOf("portal-ui")?.id).toBe("portal");
    expect(laneOf("pages/trieoh")).toBeUndefined();
    expect(["univents", "univents-ui", "portal-ui", "pages/trieoh"].map(componentName)).toEqual([
      "Univents",
      "Univents website",
      "Portal",
      "pages/trieoh",
    ]);
  });

  it("shows the API's version as live, past a failed release", () => {
    const deploys = [
      deploy("payssage/v0.3.0", "2026-12-23T10:00:00Z", { status: "failure" }),
      deploy("payssage-ui/v0.9.0", "2026-12-22T10:00:00Z"),
      deploy("payssage/v0.2.0", "2026-12-21T10:00:00Z"),
    ];
    expect(liveNow([deploys[0], deploys[1]], deploys, laneOf("payssage")!)?.tag).toBe("payssage/v0.2.0");
  });
});

describe("releases", () => {
  // Newest first, as the API answers. v0.2.0 failed, then went out when its run was tried again.
  const deploys = [
    deploy("wspr/v0.2.0", "2026-12-23T12:00:00", { runId: 2 }),
    deploy("wspr/v0.2.0", "2026-12-23T11:00:00", { runId: 2, status: "failure" }),
    deploy("identityx/v0.9.0", "2026-12-23T10:00:00"),
    deploy("wspr/v0.1.1", "2026-12-22T10:00:00", { status: "failure" }),
    deploy("wspr/v0.1.0", "2026-12-21T10:00:00"),
  ];

  it("opens by tag or by the exact run", () => {
    expect(findRelease(deploys, "wspr/v0.2.0")).toBe(deploys[0]);
    expect(findRelease(deploys, releaseKey(deploys[1]))).toBe(deploys[1]);
    expect(findRelease(deploys, "nope/v1.0.0")).toBeUndefined();
    expect(findRelease(deploys, undefined)).toBeUndefined();
  });

  it("tells two tries of one run apart", () => {
    const run = (attempt: number, completedAt: string) => ({ runId: 2, attempt, completedAt }) as CiRun;
    const runs = [run(2, "2026-12-23T11:59:50"), run(1, "2026-12-23T10:59:50")];
    expect(runOf(runs, deploys[0])?.attempt).toBe(2);
    expect(runOf(runs, deploys[1])?.attempt).toBe(1);
  });

  it("counts commits from the last release that worked, never from its own tag", () => {
    expect(previousRelease(deploys, deploys[0])).toBe(deploys[4]);
    expect(previousRelease(deploys, deploys[4])).toBeUndefined();
  });

  it("stacks each day by product, quiet days included", () => {
    const days = shippingDays([...deploys, deploy("probe/v1.0.0", "2026-12-23T09:00:00")], 3, new Date("2026-12-23T15:00:00"));
    expect(days.map((d) => [d.day, d.deploys.map((x) => x.tag)])).toEqual([
      ["2026-12-21", ["wspr/v0.1.0"]],
      ["2026-12-22", ["wspr/v0.1.1"]],
      ["2026-12-23", ["identityx/v0.9.0", "wspr/v0.2.0", "wspr/v0.2.0"]],
    ]);
  });
});

describe("timeline", () => {
  const step = (job: string, name: string, medianMs: number): CiStepStat => ({
    type: "service",
    job,
    step: name,
    runs: 20,
    medianMs,
    p90Ms: medianMs * 2,
    lastMs: medianMs,
    recentMs: [],
  });

  it("lays steps end to end in the order jobs run, and adds the quick ones up", () => {
    const result = timeline([
      step("publish", "Wait for container rollout", 60_000),
      step("runner", "Waiting for a runner", 6_000),
      step("checks", "Unit tests", 4_000),
      step("checks", "Start Trivy", 2_000),
      step("cleanup", "Something new", 9_000),
    ]);
    expect(result.phases.map((p) => [p.name, p.steps.map((s) => [s.name, s.startMs])])).toEqual([
      ["Getting ready", [["Waiting for a runner", 0]]],
      ["Checks", [["Unit tests", 6_000]]],
      ["Going live", [["Wait for the new container", 10_000]]],
    ]);
    expect([result.totalMs, result.hiddenMs, result.longest?.name]).toEqual([70_000, 2_000, "Wait for the new container"]);
  });
});

describe("commitsFor", () => {
  it("keeps the commits that name the component, exactly", () => {
    const commits = [
      { sha: "1", message: "feat(identityx): cache API keys\n\nbody" },
      { sha: "2", message: "fix(identityx-ui): stop a loop" },
      { sha: "3", message: "chore(payssage,identityx): tidy" },
      { sha: "4", message: "Tidy everything" },
    ];
    expect(commitsFor("identityx", commits)).toEqual([
      { sha: "1", text: "Cache API keys" },
      { sha: "3", text: "Tidy" },
    ]);
  });
});

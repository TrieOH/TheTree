import { cleanup, render } from "@solidjs/testing-library";
import { afterEach, describe, expect, it } from "vitest";
import { formatBytes, formatMs, formatPercent } from "../../src/features/metrics/format";
import { blacksmithMinutes, cycleBounds, monthBounds } from "../../src/features/metrics/model";
import { PlanUsage } from "../../src/features/metrics/ui/PlanUsage";

afterEach(cleanup);

describe("metrics formatting", () => {
  it("formats durations, sizes and shares", () => {
    expect(formatMs(0.6)).toBe("600 µs");
    expect(formatMs(8000)).toBe("8.0 s");
    expect(formatBytes(30_000_000)).toBe("29 MB");
    expect(formatBytes(3_400_000)).toBe("3.2 MB");
    expect(formatPercent(0.8)).toBe("80.00%");
    expect(formatPercent(null)).toBe("—");
  });

  it("turns cycles over on the 24th like the container guard", () => {
    expect(cycleBounds(new Date("2026-11-04T12:00:00Z")).start.toISOString()).toBe("2026-10-24T00:00:00.000Z");
    expect(cycleBounds(new Date("2026-11-24T00:00:00Z")).end.toISOString()).toBe("2026-12-24T00:00:00.000Z");
  });

  it("bounds Blacksmith's cycle by the calendar month", () => {
    const { start, end } = monthBounds(new Date("2026-12-31T23:59:00Z"));
    expect(start.toISOString()).toBe("2026-12-01T00:00:00.000Z");
    expect(end.toISOString()).toBe("2027-01-01T00:00:00.000Z");
  });

  it("counts Blacksmith jobs as it bills them: whole minutes, in 2 vCPU minutes", () => {
    const at = (s: number) => new Date(Date.UTC(2026, 11, 1, 0, 0, s)).toISOString();
    expect(blacksmithMinutes("blacksmith-4vcpu-ubuntu-2404-abc", at(0), at(61))).toBe(4);
    expect(blacksmithMinutes("blacksmith-2vcpu-ubuntu-2404-abc", at(0), at(5))).toBe(1);
    expect(blacksmithMinutes("GitHub Actions 1000000198", at(0), at(600))).toBe(0);
    expect(blacksmithMinutes(null, at(0), at(600))).toBe(0);
  });
});

describe("<PlanUsage>", () => {
  const DAY = 86_400_000;
  /** A cycle this many days in, with this many left. */
  const cycle = (gone: number, left: number) => ({
    start: new Date(Date.now() - gone * DAY).toISOString(),
    end: new Date(Date.now() + left * DAY).toISOString(),
  });

  it("warns when usage is on course to pass the plan, and says what the guard does", () => {
    const { container } = render(() => (
      <PlanUsage usage={[{ resource: "containers_memory", used: 10, included: 25, stopsAt: 22.5 }]} cycle={cycle(9, 21)} />
    ));
    expect(container.textContent).toContain("Close to the limit: Container memory.");
    expect(container.textContent).toContain("10.0 GiB-h of 25.0 GiB-h");
    expect(container.textContent).toContain("Containers stop at 22.5 GiB-h");
    expect(container.querySelector("[role=img] .bg-warn")).not.toBeNull();
  });

  it("paces Blacksmith minutes by their own month", () => {
    const { container } = render(() => (
      <PlanUsage
        usage={[{ resource: "ci_minutes", used: 2_400, included: 3_000, stopsAt: 2_600, cycle: cycle(20, 10) }]}
        cycle={cycle(1, 29)}
      />
    ));
    // 2,400 in two thirds of its month lands at 120%, whatever the Workers pace
    expect(container.textContent).toContain("it reaches 120%");
    expect(container.textContent).toContain("At 2.6K, releases move to GitHub's own machines.");
  });

  it("stays calm behind the pace, and gives small things one line", () => {
    const { container } = render(() => (
      <PlanUsage usage={[{ resource: "workers_requests", used: 50_000, included: 10_000_000 }]} cycle={cycle(9, 21)} />
    ));
    expect(container.textContent).toContain("Nothing is close to its limit.");
    expect(container.querySelector(".bg-warn")).toBeNull();
    expect(container.querySelector("[role=img]")).toBeNull();
    expect(container.textContent).toContain("Barely used");
  });
});

describe("cold start summary", () => {
  it("weights the typical time by each day's starts and keeps the worst p95", async () => {
    const { summarize } = await import("../../src/features/metrics/cold-starts");
    const rows = [
      { service: "identityx" as const, day: "2026-11-03", count: 6, failed: 2, p50Ms: 4000, p95Ms: 9800 },
      { service: "identityx" as const, day: "2026-11-04", count: 2, failed: 0, p50Ms: 2000, p95Ms: 6100 },
      { service: "payssage" as const, day: "2026-11-04", count: 5, failed: 0, p50Ms: 1, p95Ms: 1 },
      { service: "identityx" as const, day: "2026-10-01", count: 99, failed: 9, p50Ms: 1, p95Ms: 99_999 },
    ];

    const week = summarize(rows, "identityx", 7, new Date("2026-11-04T19:00:00Z"));
    expect(week).toMatchObject({ count: 8, failed: 2, typicalMs: 3500, worstP95Ms: 9800 });
    expect(week.daily).toEqual([0, 0, 0, 0, 0, 6, 2]);
    expect(summarize(rows, "informd", 7, new Date("2026-11-04T19:00:00Z"))).toMatchObject({ count: 0, typicalMs: null });
  });
});

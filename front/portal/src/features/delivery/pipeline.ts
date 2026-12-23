import type { CiMetricStat, CiStepStat } from "./model";

// Turns the raw per-step timings and recorded numbers of one pipeline into
// what a person reads: the steps that take time, and the numbers that say
// something. GitHub reports ~30 steps per pipeline, most of them runner
// bookkeeping that takes no time; the actions record ~100 numbers, most of
// them zero.

/** The step's name without commit pins: `Run useblacksmith/checkout@2b9f…` → `Checkout`. */
export function stepLabel(step: string): string {
  const name = step.replace(/@[0-9a-f]{7,40}\b/, "");
  if (/^(Post )?Run \S*checkout$/.test(name)) return name.startsWith("Post ") ? "Post checkout" : "Checkout";
  return name.replace(/^Run (\S+\/\S+)$/, "$1");
}

/** A step whose last run took at least twice its median and 20 s more. One that is usually skipped has no usual time. */
export function isSlowLastRun(step: CiStepStat): boolean {
  return step.runs >= 5 && step.medianMs > 0 && step.lastMs >= 2 * step.medianMs && step.lastMs - step.medianMs >= 20_000;
}

const SEVERITIES = ["CRITICAL", "HIGH", "MEDIUM", "LOW"] as const;

export interface PipelineNumbers {
  /** Trivy findings in the last run, summed over every scanned path; null when nothing was scanned. */
  findings: { severity: (typeof SEVERITIES)[number]; count: number }[] | null;
  scannedPaths: number;
  /** Test counts of the last run, per mode (short, integration). */
  tests: { mode: string; pass: number; fail: number; skip: number }[];
  /** The five slowest tests that take a second or more. */
  slowTests: { test: string; pkg: string; mode: string; medianS: number; lastS: number }[];
  /** Everything else that isn't zero in every run. */
  other: CiMetricStat[];
}

export function pipelineNumbers(metrics: readonly CiMetricStat[]): PipelineNumbers {
  const findings = metrics.filter((m) => m.source === "scan/trivy" && m.name === "findings");
  const tests = metrics.filter((m) => m.source === "go/test" && /^tests_(pass|fail|skip)$/.test(m.name));
  const slow = metrics.filter((m) => m.name === "slow_test_seconds");
  const summarized = new Set([...findings, ...tests, ...slow]);

  const modes = [...new Set(tests.map((m) => m.labels.mode ?? ""))].sort();
  const count = (mode: string, name: string) =>
    tests.find((m) => (m.labels.mode ?? "") === mode && m.name === name)?.last ?? 0;

  return {
    findings: findings.length
      ? SEVERITIES.map((severity) => ({
          severity,
          count: findings.filter((m) => m.labels.severity === severity).reduce((sum, m) => sum + m.last, 0),
        }))
      : null,
    scannedPaths: new Set(findings.map((m) => m.labels.path)).size,
    tests: modes.map((mode) => ({
      mode,
      pass: count(mode, "tests_pass"),
      fail: count(mode, "tests_fail"),
      skip: count(mode, "tests_skip"),
    })),
    slowTests: slow
      .filter((m) => m.median >= 1)
      .sort((a, b) => b.median - a.median)
      .slice(0, 5)
      .map((m) => ({
        test: m.labels.test ?? "",
        pkg: m.labels.package ?? "",
        mode: m.labels.mode ?? "",
        medianS: m.median,
        lastS: m.last,
      })),
    other: metrics.filter((m) => !summarized.has(m) && !(m.last === 0 && m.median === 0)),
  };
}

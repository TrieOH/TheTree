import { For, Show } from "solid-js";
import { Chapter } from "@/shared/charts/Chapter";
import type { PipelineNumbers } from "../../pipeline";

/** What the newest run tested and scanned, and which tests are slow. */
export function Checks(props: { numbers: PipelineNumbers }) {
  const sum = (key: "pass" | "fail") => props.numbers.tests.reduce((total, t) => total + t[key], 0);
  const found = () => (props.numbers.findings ?? []).filter((f) => f.count > 0);
  const slowest = () => props.numbers.slowTests[0]?.medianS ?? 1;
  return (
    <Chapter
      title="Checks"
      say={
        <>
          <p>
            <Show when={props.numbers.tests.length > 0}>
              The newest run passed <b>{sum("pass").toLocaleString("en")} tests</b>
              <Show when={sum("fail") > 0} fallback=" and failed none. ">
                , and <b class="!text-destructive dark:!text-destructive-foreground">{sum("fail")} failed</b>.{" "}
              </Show>
            </Show>
            <Show when={props.numbers.findings}>
              The security scan found{" "}
              <b>
                {found()
                  .map((f) => `${f.count} ${f.severity.toLowerCase()}`)
                  .join(", ") || "nothing"}
              </b>
              .
            </Show>
          </p>
          <Show when={props.numbers.slowTests.length > 0}>
            <p>These are the slowest tests.</p>
          </Show>
        </>
      }
    >
      <ul class="space-y-3">
        <For each={props.numbers.slowTests}>
          {(test) => (
            <li class="grid grid-cols-[minmax(0,1fr)_auto] gap-x-3 gap-y-1.5" title={`${test.pkg}.${test.test}, last ${test.lastS.toFixed(1)} s`}>
              <span class="truncate font-mono text-[12.5px]">{test.test.replace(/^Test/, "")}</span>
              <span class="text-[13px] tabular-nums text-muted-foreground">{test.medianS.toFixed(1)} s</span>
              <i class="col-span-2 h-1.5 min-w-1 rounded-full bg-[var(--svc-univents)]" style={{ width: `${(test.medianS / slowest()) * 100}%` }} />
            </li>
          )}
        </For>
      </ul>
    </Chapter>
  );
}

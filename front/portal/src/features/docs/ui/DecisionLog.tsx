import { Link } from "@tanstack/solid-router";
import { cn } from "@trieoh/ui-solid";
import { For, createMemo, createSignal } from "solid-js";
import { elbowPath } from "@/shared/charts/geometry";
import { formatDate, isSuperseded } from "../adr";
import type { DocLink } from "../catalog";
import { decisionLines, type DecisionLine } from "../decision-lines";

const ROW = 62;
const LANE = 11;
/** Where a line leaves or enters a row, off its middle so the two never meet. */
const OFF = 6;

/** Every decision, newest first, with a line from each one to the one it replaced. */
export function DecisionLog(props: { docs: readonly DocLink[] }) {
  const [pointed, setPointed] = createSignal<string | null>(null, { name: "decision-pointed" });
  const lines = createMemo(() => decisionLines(props.docs), { name: "decision-lines" });
  const gutter = () => 24 + (1 + Math.max(-1, ...lines().map((line) => line.lane))) * LANE;
  const edge = () => gutter() - 8;
  const rows = createMemo(() => new Map(props.docs.map((doc, i) => [doc.meta.number, i])), { name: "decision-rows" });
  const y = (number: string, side: 1 | -1) => rows().get(number)! * ROW + ROW / 2 + side * OFF;
  const path = (line: DecisionLine, from: string) => {
    const x = edge() - 14 - line.lane * LANE;
    return elbowPath([[edge(), y(from, 1)], [x, y(from, 1)], [x, y(line.old, -1)], [edge(), y(line.old, -1)]], 7);
  };
  const touches = (line: DecisionLine) => line.old === pointed() || line.by.includes(pointed()!);
  const dimmed = (line: DecisionLine) => lines().some(touches) && !touches(line);

  return (
    <div class="relative" style={{ "padding-left": `${gutter()}px` }} onPointerLeave={() => setPointed(null)}>
      <svg class="absolute left-0 top-0 text-accent" width={gutter()} height={props.docs.length * ROW} aria-hidden="true">
        <For each={lines()}>
          {(line) => (
            <g class={cn("transition-opacity", dimmed(line) && "opacity-15")} stroke="currentColor" stroke-width="1.5" fill="none">
              <For each={line.by}>
                {(from) => (
                  <>
                    <path d={path(line, from)} />
                    <circle cx={edge()} cy={y(from, 1)} r="2.6" fill="currentColor" />
                  </>
                )}
              </For>
              <circle cx={edge()} cy={y(line.old, -1)} r="3" fill="var(--background)" />
            </g>
          )}
        </For>
      </svg>
      <ol>
        <For each={props.docs}>
          {(doc) => (
            <li class="border-b border-border" style={{ height: `${ROW}px` }}>
              <Link
                to="/docs/$category/$slug"
                params={{ category: "decisions", slug: doc.slug }}
                onPointerEnter={() => setPointed(doc.meta.number ?? null)}
                onFocus={() => setPointed(doc.meta.number ?? null)}
                class={cn(
                  "group grid h-full grid-cols-[minmax(0,1fr)_auto] items-center gap-3 sm:grid-cols-[48px_minmax(0,1fr)_60px]",
                  isSuperseded(doc.meta) && "opacity-50 hover:opacity-100 focus-visible:opacity-100",
                )}
              >
                <span class="font-mono text-[12.5px] text-muted-foreground max-sm:hidden">{doc.meta.number?.replace("ADR-", "")}</span>
                <span class="min-w-0">
                  <b class="block font-medium leading-snug group-hover:text-accent max-sm:line-clamp-2 sm:truncate">{doc.meta.title ?? doc.slug}</b>
                  <small class="block truncate text-[13px] text-muted-foreground max-sm:hidden">{doc.meta.summary}</small>
                </span>
                <time datetime={doc.meta.date} class="text-right text-[13px] tabular-nums text-muted-foreground">
                  {formatDate(doc.meta.date, false)}
                </time>
              </Link>
            </li>
          )}
        </For>
      </ol>
    </div>
  );
}

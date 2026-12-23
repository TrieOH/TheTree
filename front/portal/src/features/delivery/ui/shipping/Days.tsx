import { Link } from "@tanstack/solid-router";
import { cn } from "@trieoh/ui-solid";
import { For, Show, createMemo, createSignal } from "solid-js";
import { notesFor } from "@/features/patch-notes/model";
import { formatClock, formatIsoDay } from "@/shared/lib/time";
import type { Deploy } from "../../model";
import { isSite, laneOf, releaseKey, releaseName, shippingDays, type Lane } from "../../shipping";
import { formatDuration, isFailed, timeToRestore } from "../../stats";

const ring = "shadow-[0_0_0_1.5px_var(--background),0_0_0_3px_var(--foreground)]";

function describe(deploy: Deploy): string {
  const end = isFailed(deploy) ? "failed" : deploy.status === "cancelled" ? "was cancelled" : "went live";
  return `${releaseName(deploy)} ${end} at ${formatClock(new Date(deploy.at))}${notesFor(deploy.tag).length ? ", with a patch note" : ""}`;
}

/** The square's color: a website is a lighter shade of its product. */
const paint = (deploy: Deploy) => {
  if (isFailed(deploy)) return "var(--bad)";
  const color = laneOf(deploy.component)!.color;
  return isSite(deploy.component) ? `color-mix(in srgb, ${color} 42%, var(--background))` : color;
};

const NoteMark = () => <span class="absolute inset-[34%] rounded-full bg-background" />;

/** Two weeks of releases: every square is one, stacked on the day it went out. */
export function Days(props: { deploys: readonly Deploy[]; only: Lane["id"] | null; open: string | null; onOpen: () => void }) {
  const [pointed, setPointed] = createSignal<string | null>(null, { name: "shipping-read" });
  const days = createMemo(() => shippingDays(props.deploys), { name: "shipping-days" });
  const shown = (deploy: Deploy) => props.only === null || laneOf(deploy.component)?.id === props.only;
  const counted = createMemo(() => days().flatMap((d) => d.deploys).filter(shown), { name: "shipping-counted" });
  const summary = () => {
    const failed = counted().filter(isFailed).length;
    const fixed = failed ? timeToRestore(props.deploys) : null;
    return `${counted().length} ${counted().length === 1 ? "release" : "releases"}, ${failed || "none"} failed${
      fixed === null ? "" : `. A failure is usually fixed in ${formatDuration(fixed)}`
    }`;
  };

  return (
    <section class="px-4 pb-9 pt-5 sm:px-8" onPointerLeave={() => setPointed(null)}>
      <header class="mb-4 flex flex-wrap items-baseline justify-between gap-x-6 gap-y-1">
        <h2 class="font-heading text-[21px] font-semibold tracking-[-0.03em]">Last two weeks</h2>
        <p class="text-[13.5px] tabular-nums text-muted-foreground" aria-live="polite">
          {pointed() ?? summary()}
        </p>
      </header>

      {/* A column per day. On a phone each day is a row instead, newest first, so a square is big enough to tap. */}
      <div class="flex flex-col-reverse md:grid md:min-h-[120px] md:grid-cols-[repeat(14,minmax(0,1fr))] md:items-end md:gap-[9px]">
        <For each={days()} keyed={(day) => day.day}>
          {(day, i) => (
            <div class="flex items-center gap-4 border-b border-border py-2 md:flex-col-reverse md:items-stretch md:gap-[7px] md:border-0 md:p-0">
              <span
                class={cn(
                  "w-12 shrink-0 text-[12px] tabular-nums md:w-auto md:border-t md:border-border md:pt-1.5",
                  i() === 13 ? "text-foreground" : "text-muted-foreground",
                )}
              >
                {i() === 13 ? "today" : (
                  <>
                    <span class={i() === 0 ? undefined : "md:hidden"}>{formatIsoDay(day().day)}</span>
                    <Show when={i() > 0}>
                      <span class="max-md:hidden">{Number(day().day.slice(8))}</span>
                    </Show>
                  </>
                )}
              </span>
              <div class="flex min-w-0 flex-1 flex-wrap gap-1.5 md:flex-none md:flex-wrap-reverse md:content-start md:gap-[3px]">
                <For each={day().deploys} keyed={releaseKey}>
                  {(deploy) => (
                    <Link
                      to="/shipping"
                      search={{ release: releaseKey(deploy()) }}
                      replace
                      resetScroll={false}
                      aria-label={describe(deploy())}
                      aria-current={props.open === releaseKey(deploy()) ? "true" : undefined}
                      onPointerEnter={() => setPointed(describe(deploy()))}
                      onFocus={() => setPointed(describe(deploy()))}
                      onClick={props.onOpen}
                      class={cn(
                        "relative size-6 rounded-[4px] transition-opacity hover:opacity-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring md:aspect-square md:size-auto md:w-[calc((100%-9px)/4)] md:rounded-[3px]",
                        props.open === releaseKey(deploy()) && ring,
                        !shown(deploy()) && "opacity-10",
                      )}
                      style={{ "background-color": paint(deploy()) }}
                    >
                      <Show when={notesFor(deploy().tag).length > 0}>
                        <NoteMark />
                      </Show>
                    </Link>
                  )}
                </For>
                <Show when={day().deploys.length === 0}>
                  <span class="text-[13px] text-muted-foreground md:hidden">nothing released</span>
                </Show>
              </div>
            </div>
          )}
        </For>
      </div>

      <ul class="mt-4 flex flex-wrap gap-x-[18px] gap-y-1.5 text-[13px] text-muted-foreground">
        <Key color="var(--key)" label="API" />
        <Key color="color-mix(in srgb, var(--key) 42%, var(--background))" label="website" />
        <Key color="var(--bad)" label="failed" />
        <Key color="var(--key)" label="has a patch note" note />
        <li class="md:ml-auto">Click a square to open it.</li>
      </ul>
    </section>
  );
}

function Key(props: { color: string; label: string; note?: boolean }) {
  return (
    <li class="flex items-center gap-1.5">
      <i class="relative size-[11px] rounded-[3px] [--key:var(--muted-foreground)]" style={{ "background-color": props.color }}>
        <Show when={props.note}>
          <NoteMark />
        </Show>
      </i>
      {props.label}
    </li>
  );
}

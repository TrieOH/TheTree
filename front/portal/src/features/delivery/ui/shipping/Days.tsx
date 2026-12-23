import { Link } from "@tanstack/solid-router";
import { cn } from "@trieoh/ui-solid";
import { Show, createMemo, createSignal } from "solid-js";
import { notesFor } from "@/features/patch-notes/model";
import { DayStacks, Key, SQUARE } from "@/shared/charts/DayStacks";
import { formatClock } from "@/shared/lib/time";
import type { Deploy } from "../../model";
import { isSite, laneOf, releaseKey, releaseName, shippingDays, type Lane } from "../../shipping";
import { formatDuration, isFailed, timeToRestore } from "../../stats";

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
  const counted = createMemo(() => days().flatMap((d) => d.items).filter(shown), { name: "shipping-counted" });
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

      <DayStacks days={days()} keyOf={releaseKey} empty="nothing released">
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
              SQUARE,
              props.open === releaseKey(deploy()) && "ring-2 ring-foreground ring-offset-2 ring-offset-background",
              !shown(deploy()) && "opacity-10",
            )}
            style={{ "background-color": paint(deploy()) }}
          >
            <Show when={notesFor(deploy().tag).length > 0}>
              <NoteMark />
            </Show>
          </Link>
        )}
      </DayStacks>

      <ul class="mt-4 flex flex-wrap gap-x-[18px] gap-y-1.5 text-[13px] text-muted-foreground">
        <Key color="var(--key)">API</Key>
        <Key color="color-mix(in srgb, var(--key) 42%, var(--background))">website</Key>
        <Key color="var(--bad)">failed</Key>
        <Key color="var(--key)" mark={<NoteMark />}>
          has a patch note
        </Key>
        <li class="md:ml-auto">Click a square to open it.</li>
      </ul>
    </section>
  );
}

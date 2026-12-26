import { dynamic, type JSX } from "@solidjs/web";
import { For, Show, createMemo, createSignal } from "solid-js";
import ClosedIcon from "~icons/lucide/circle-check";
import OpenedIcon from "~icons/lucide/circle-dot";
import MergedIcon from "~icons/lucide/git-merge";
import RocketIcon from "~icons/lucide/rocket";
import FailedIcon from "~icons/lucide/triangle-alert";
import { localDay } from "@/shared/charts/days";
import { formatClock, formatIsoDay } from "@/shared/lib/time";
import { Pills } from "@/shared/ui/pills";
import { TargetLink } from "@/shared/ui/target-link";
import type { Happening, HappeningKind, Source } from "../model";

const ICON: Record<HappeningKind, (props: { class?: string }) => JSX.Element> = {
  released: RocketIcon,
  failed: FailedIcon,
  merged: MergedIcon,
  opened: OpenedIcon,
  closed: ClosedIcon,
};

const PAGE = 40;
const SOURCES: readonly Source[] = ["GitHub", "Linear", "Cloudflare"];

/** What happened lately, by day. */
export function Feed(props: { title: string; happenings: readonly Happening[] }) {
  const [source, setSource] = createSignal<Source | "All">("All", { name: "feed-source" });
  const [limit, setLimit] = createSignal(PAGE, { name: "feed-limit" });
  const shown = createMemo(() => props.happenings.filter((h) => source() === "All" || h.source === source()), { name: "feed-shown" });
  const days = createMemo(
    () => {
      const byDay = new Map<string, Happening[]>();
      for (const h of shown().slice(0, limit())) byDay.set(h.day, [...(byDay.get(h.day) ?? []), h]);
      return [...byDay].map(([day, items]) => ({ day, items }));
    },
    { name: "feed-days" },
  );
  const today = new Date();
  const yesterday = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1);
  const dayName = (day: string) => (day === localDay(today) ? "Today" : day === localDay(yesterday) ? "Yesterday" : formatIsoDay(day));

  return (
    <section class="px-4 pb-10 pt-5 sm:px-6">
      <h2 class="font-heading text-[20px] font-semibold tracking-[-0.03em]">{props.title}</h2>
      <Pills
        label="Where it happened"
        class="-mx-2.5 mt-2"
        items={(["All", ...SOURCES] as const).map((value) => ({ value, label: value }))}
        value={source()}
        onChange={(next) => {
          setSource(next);
          setLimit(PAGE);
        }}
      />
      <Show when={shown().length > 0} fallback={<p class="py-4 text-muted-foreground">Nothing from here lately.</p>}>
        <For each={days()} keyed={(day) => day.day}>
          {(day) => (
            <>
              <h3 class="pb-1.5 pt-5 font-heading text-[14px] font-semibold">{dayName(day().day)}</h3>
              <ol class="divide-y divide-border border-b border-border">
                <For each={day().items} keyed={(item) => item.id}>
                  {(item) => {
                    const Icon = dynamic(() => ICON[item().kind]);
                    return (
                      <li>
                        <TargetLink target={item().target} class="grid grid-cols-[42px_18px_minmax(0,1fr)] gap-2.5 py-2.5 hover:text-accent">
                          <time class="text-[13px] leading-5 tabular-nums text-muted-foreground" datetime={item().at ?? item().day}>
                            {item().at ? formatClock(new Date(item().at!)) : ""}
                          </time>
                          <span class="pt-px" style={{ color: item().kind === "failed" ? "var(--warn)" : item().color }}>
                            <Icon class="size-4.25" />
                          </span>
                          <span>
                            <b class="block font-medium leading-snug">{item().title}</b>
                            <small class="text-[12.5px] text-muted-foreground">{item().detail}</small>
                          </span>
                        </TargetLink>
                      </li>
                    );
                  }}
                </For>
              </ol>
            </>
          )}
        </For>
        <Show when={shown().length > limit()}>
          <button type="button" class="mt-4 font-medium text-accent hover:underline" onClick={() => setLimit(limit() + PAGE)}>
            Show older
          </button>
        </Show>
      </Show>
    </section>
  );
}

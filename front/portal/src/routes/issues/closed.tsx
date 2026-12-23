import { createFileRoute } from "@tanstack/solid-router";
import { For, Show, createMemo, createSignal } from "solid-js";
import { median } from "@/features/delivery/stats";
import { loadIssues } from "@/features/issues/api";
import { ownerOf, ownersIn, openFor } from "@/features/issues/stats";
import { DayStacks, Key, SQUARE } from "@/shared/charts/DayStacks";
import { localDay, stackByDay } from "@/shared/charts/days";
import { formatIsoDay, formatSpan } from "@/shared/lib/time";
import { LineList } from "@/shared/ui/line-list";

export const Route = createFileRoute("/issues/closed")({
  loader: () => loadIssues(),
  head: () => ({ meta: [{ title: "Closed issues · TrieOH dev" }] }),
  component: ClosedPage,
});

const LISTED = 40;

function ClosedPage() {
  const data = Route.useLoaderData();
  const [day, setDay] = createSignal<string | null>(null, { name: "closed-day" });
  const [read, setRead] = createSignal<string | null>(null, { name: "closed-read" });
  const done = createMemo(
    () =>
      data()
        .issues.filter((issue) => issue.stateType === "completed" && issue.completedAt)
        .sort((a, b) => b.completedAt!.localeCompare(a.completedAt!)),
    { name: "closed-issues" },
  );
  const owners = createMemo(() => ownersIn(done()), { name: "closed-owners" });
  const days = createMemo(
    () => {
      const rank = new Map(owners().map((owner, i) => [owner.id, i]));
      return stackByDay(done(), (issue) => issue.completedAt!, { order: (a, b) => rank.get(ownerOf(a).id)! - rank.get(ownerOf(b).id)! });
    },
    { name: "closed-days" },
  );
  const shown = createMemo(
    () => {
      const [first, only] = [days()[0].day, day()];
      return done().filter((issue) => {
        const on = localDay(new Date(issue.completedAt!));
        return only ? on === only : on >= first;
      });
    },
    { name: "closed-shown" },
  );
  const recent = () => days().flatMap((d) => d.items);
  const usual = () => median(recent().map((issue) => openFor(issue)!));

  return (
    <div class="px-4 pb-10 pt-6 sm:px-8">
      <h1 class="font-heading text-[26px] font-semibold leading-tight tracking-[-0.035em]">
        {recent().length} {recent().length === 1 ? "issue" : "issues"} closed in two weeks
      </h1>
      <Show when={usual()}>
        {(ms) => <p class="mt-1 text-muted-foreground">Half of them within {formatSpan(ms())} of being opened.</p>}
      </Show>
      <p class="mb-3.5 mt-3 h-5 truncate text-[13.5px]" aria-live="polite">
        {read() ?? <span class="text-muted-foreground">Every square is one closed issue. Click one to see its day.</span>}
      </p>
      <div onPointerLeave={() => setRead(null)}>
        <DayStacks days={days()} keyOf={(issue) => issue.id} empty="nothing closed" dimmed={(d) => day() !== null && day() !== d}>
          {(issue, on) => (
            <button
              type="button"
              aria-label={`${issue().identifier}: ${issue().title}`}
              onPointerEnter={() => setRead(`${issue().identifier}  ${issue().title}`)}
              onFocus={() => setRead(`${issue().identifier}  ${issue().title}`)}
              onClick={() => setDay(day() === on() ? null : on())}
              class={SQUARE}
              style={{ "background-color": ownerOf(issue()).color }}
            />
          )}
        </DayStacks>
      </div>
      <ul class="mt-4 flex flex-wrap gap-x-[18px] gap-y-1.5 text-[13px] text-muted-foreground">
        <For each={ownersIn(recent())} keyed={(owner) => owner.id}>
          {(owner) => <Key color={owner().color}>{owner().name}</Key>}
        </For>
      </ul>

      <div class="mb-1 mt-9 flex items-baseline justify-between gap-4">
        <h2 class="font-heading text-[19px] font-semibold tracking-[-0.03em]">
          {day() ? `Closed on ${formatIsoDay(day()!)}` : "Newest first"}
        </h2>
        <Show when={day()}>
          <button type="button" class="font-medium text-accent hover:underline" onClick={() => setDay(null)}>
            Show all
          </button>
        </Show>
      </div>
      <Show when={shown().length > 0} fallback={<p class="py-3 text-muted-foreground">Nothing was closed.</p>}>
        <LineList
          lines={shown()
            .slice(0, day() ? undefined : LISTED)
            .map((issue) => ({
              href: issue.url ?? "https://linear.app/trieoh",
              before: issue.identifier,
              dot: ownerOf(issue).color,
              text: issue.title,
              after: `took ${formatSpan(openFor(issue)!)}`,
            }))}
        />
      </Show>
    </div>
  );
}

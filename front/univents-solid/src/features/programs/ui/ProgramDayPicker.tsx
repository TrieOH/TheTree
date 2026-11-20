import type { JSX } from "@solidjs/web";
import { Button, DropdownMenu, cn } from "@trieoh/ui-solid";
import { For, createEffect, createSignal, onSettled } from "solid-js";
import CheckIcon from "~icons/lucide/check";
import ChevronDownIcon from "~icons/lucide/chevron-down";
import ChevronLeftIcon from "~icons/lucide/chevron-left";
import ChevronRightIcon from "~icons/lucide/chevron-right";

type Icon = (props: { class?: string }) => JSX.Element;
const Check = CheckIcon as unknown as Icon;
const ChevronDown = ChevronDownIcon as unknown as Icon;
const ChevronLeft = ChevronLeftIcon as unknown as Icon;
const ChevronRight = ChevronRightIcon as unknown as Icon;

/** More days than this and a row of pills stops being scannable: use a menu. */
export const PILLS_LIMIT = 14;

export type PickerDay = { key: string; date: string };

const short = (value: string) =>
  new Date(value)
    .toLocaleDateString("pt-BR", { weekday: "short", day: "numeric", month: "short" })
    .replace(/\./g, "");
const long = (value: string) =>
  new Date(value).toLocaleDateString("pt-BR", {
    weekday: "short",
    day: "numeric",
    month: "long",
  });

/** The day to open on: today, else the next one with activities, else the last. */
export function initialDay(days: PickerDay[], now = new Date()): string {
  const today = now.toLocaleDateString("sv-SE");
  return (
    days.find((day) => day.key === today) ??
    days.find((day) => day.key > today) ??
    days.at(-1) ??
    days[0]
  )?.key ?? "";
}

export function ProgramDayPicker(props: {
  days: PickerDay[];
  value: string;
  onChange: (key: string) => void;
}) {
  const index = () => props.days.findIndex((day) => day.key === props.value);
  const step = (delta: number) => {
    const next = props.days[index() + delta];
    if (next) props.onChange(next.key);
  };
  const compact = () => props.days.length > PILLS_LIMIT;

  return (
    <div class="mx-auto flex max-w-3xl items-center gap-1.5">
      <Button
        variant="ghost"
        size="icon"
        aria-label="Dia anterior"
        disabled={index() <= 0}
        onClick={() => step(-1)}
      >
        <ChevronLeft class="size-4" />
      </Button>
      {compact() ? (
        <DayMenu days={props.days} value={props.value} onChange={props.onChange} />
      ) : (
        <DayPills days={props.days} value={props.value} onChange={props.onChange} />
      )}
      <Button
        variant="ghost"
        size="icon"
        aria-label="Próximo dia"
        disabled={index() === props.days.length - 1}
        onClick={() => step(1)}
      >
        <ChevronRight class="size-4" />
      </Button>
    </div>
  );
}

/** Pills in a scroller: the edges fade where there is more, and the active one is kept in view. */
function DayPills(props: {
  days: PickerDay[];
  value: string;
  onChange: (key: string) => void;
}) {
  const [more, setMore] = createSignal({ left: false, right: false });
  let list: HTMLDivElement | undefined;

  const measure = () => {
    if (!list) return;
    setMore({
      left: list.scrollLeft > 4,
      right: list.scrollLeft + list.clientWidth < list.scrollWidth - 4,
    });
  };
  onSettled(() => {
    measure();
    if (!list) return;
    const observer = new ResizeObserver(measure);
    observer.observe(list);
    return () => observer.disconnect();
  });
  createEffect(
    () => props.value,
    (value) => {
      list
        ?.querySelector<HTMLElement>(`[data-day="${value}"]`)
        ?.scrollIntoView({ inline: "center", block: "nearest", behavior: "smooth" });
    },
  );

  const fade = () => {
    const { left, right } = more();
    if (!left && !right) return undefined;
    const from = left ? "transparent, black 2rem" : "black, black";
    const to = right ? "black calc(100% - 2rem), transparent" : "black, black";
    return `linear-gradient(to right, ${from}, ${to})`;
  };

  return (
    <div
      ref={(element) => {
        list = element;
      }}
      role="group"
      aria-label="Dia da programação"
      onScroll={measure}
      class="flex min-w-0 flex-1 gap-1.5 overflow-x-auto py-1 scrollbar-none"
      style={{ "mask-image": fade(), "-webkit-mask-image": fade() }}
    >
      <For each={props.days}>
        {(day) => (
          <button
            type="button"
            data-day={day.key}
            aria-pressed={day.key === props.value ? "true" : "false"}
            onClick={() => props.onChange(day.key)}
            class={cn(
              "shrink-0 whitespace-nowrap rounded-full border px-3.5 py-1.5 text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
              day.key === props.value
                ? "border-primary bg-primary text-primary-foreground"
                : "border-border text-muted-foreground hover:bg-muted hover:text-foreground",
            )}
          >
            {short(day.date)}
          </button>
        )}
      </For>
    </div>
  );
}

/** For long events: one button with the chosen day and a menu grouped by week. */
function DayMenu(props: {
  days: PickerDay[];
  value: string;
  onChange: (key: string) => void;
}) {
  const current = () => props.days.find((day) => day.key === props.value);
  const position = () =>
    props.days.findIndex((day) => day.key === props.value) + 1;

  const items = () => {
    const weeks = new Map<string, PickerDay[]>();
    for (const day of props.days) {
      const start = weekStart(day.key);
      weeks.set(start, [...(weeks.get(start) ?? []), day]);
    }
    return [...weeks.entries()].flatMap(([start, days]) => [
      { id: `week-${start}`, separator: true as const, label: weekLabel(days) },
      ...days.map((day) => ({
        id: day.key,
        label: long(day.date),
        icon: day.key === props.value ? <Check class="size-4" /> : <span class="size-4" />,
        onSelect: () => props.onChange(day.key),
      })),
    ]);
  };

  return (
    <DropdownMenu
      ariaLabel="Escolher o dia"
      width={260}
      trigger={(trigger) => (
        <Button {...trigger} variant="outline" class="min-w-0 flex-1 justify-between">
          <span class="truncate">
            {current() ? long(current()!.date) : "Escolher o dia"}
          </span>
          <span class="flex shrink-0 items-center gap-1.5 text-xs font-normal text-muted-foreground">
            {position()} de {props.days.length}
            <ChevronDown class="size-4" />
          </span>
        </Button>
      )}
      items={items()}
    />
  );
}

/** Monday of the week that holds the day, as yyyy-mm-dd. */
function weekStart(key: string): string {
  const date = new Date(`${key}T12:00:00`);
  date.setDate(date.getDate() - ((date.getDay() + 6) % 7));
  return date.toLocaleDateString("sv-SE");
}

function weekLabel(days: PickerDay[]): string {
  const day = (value: string) =>
    new Date(value).toLocaleDateString("pt-BR", { day: "numeric", month: "short" }).replace(/\./g, "");
  const first = days[0].date;
  const last = days[days.length - 1].date;
  return first === last ? day(first) : `${day(first)} – ${day(last)}`;
}

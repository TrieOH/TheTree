import type { JSX } from "@solidjs/web";
import { Button, DatePicker, cn } from "@trieoh/ui-solid";
import { For, createEffect, createSignal, onSettled } from "solid-js";
import ChevronLeftIcon from "~icons/lucide/chevron-left";
import ChevronRightIcon from "~icons/lucide/chevron-right";

type Icon = (props: { class?: string }) => JSX.Element;
const ChevronLeft = ChevronLeftIcon as unknown as Icon;
const ChevronRight = ChevronRightIcon as unknown as Icon;

/** More days than this and a row of pills stops being scannable: use a menu. */
export const PILLS_LIMIT = 14;

export type PickerDay = { key: string; date: string };

const short = (value: string) =>
  new Date(value)
    .toLocaleDateString("pt-BR", { weekday: "short", day: "numeric", month: "short" })
    .replace(/\./g, "");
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
        <DayCalendar days={props.days} value={props.value} onChange={props.onChange} />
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

/** For long events: the shared calendar, with only the days that have activities enabled. */
function DayCalendar(props: {
  days: PickerDay[];
  value: string;
  onChange: (key: string) => void;
}) {
  const keys = () => new Set(props.days.map((day) => day.key));
  const toKey = (date: Date) => date.toLocaleDateString("sv-SE");
  return (
    <DatePicker
      ariaLabel="Escolher o dia"
      class="min-w-0 flex-1 justify-start"
      clearable={false}
      value={new Date(`${props.value}T12:00:00`)}
      min={new Date(`${props.days[0].key}T00:00:00`)}
      max={new Date(`${props.days[props.days.length - 1].key}T23:59:59`)}
      isDateDisabled={(date) => !keys().has(toKey(date))}
      onChange={(date) => {
        if (date) props.onChange(toKey(date));
      }}
    />
  );
}

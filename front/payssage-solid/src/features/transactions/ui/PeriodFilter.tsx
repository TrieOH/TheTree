import { cn, DateRangePicker, ToggleGroup } from "@trieoh/ui-solid";
import { keysOf } from "@/shared/lib/keys-of";
import {
  periodLabels,
  periodText,
  writePeriod,
  type Period,
  type PeriodKey,
  type PeriodSearch,
} from "../model/period";

const presets = keysOf(periodLabels).map((value) => ({
  value: value as PeriodKey,
  label: periodLabels[value],
}));
/** All in one box as tall as the controls beside it. */
const part =
  "h-full rounded-none border-0 px-3 text-[13px] focus-visible:ring-inset focus-visible:ring-offset-0 max-sm:grow max-sm:px-1.5";

export function PeriodFilter(props: {
  period: Period;
  onChange: (period: PeriodSearch) => void;
}) {
  const custom = () => props.period.key === "custom";
  return (
    <div class="flex h-[var(--control-md,2.25rem)] overflow-hidden rounded-md border border-border max-sm:w-full">
      <ToggleGroup
        ariaLabel="Período"
        size="md"
        shape="sharp"
        class="flex-nowrap gap-0 max-sm:grow"
        itemClass={part}
        items={presets}
        value={props.period.key}
        onChange={(key) => {
          if (key !== "custom") props.onChange(writePeriod(key));
        }}
      />
      <DateRangePicker
        class={cn(
          part,
          "gap-1.5 border-l font-normal",
          custom()
            ? "bg-foreground/10 hover:bg-foreground/10"
            : "bg-transparent text-muted-foreground",
        )}
        ariaLabel={
          custom() ? `Datas: ${periodText(props.period)}` : "Escolher datas"
        }
        placeholder="Datas"
        label={custom() ? periodText(props.period) : undefined}
        max={new Date()}
        value={
          custom()
            ? { from: props.period.from, to: props.period.to }
            : { from: null, to: null }
        }
        onChange={(range) => props.onChange(writePeriod(range))}
        clearable
      />
    </div>
  );
}

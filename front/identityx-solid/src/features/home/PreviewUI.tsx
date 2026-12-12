import type { JSX } from "@solidjs/web";
import { cn } from "@trieoh/ui-solid";

export const previewCard =
  "w-full overflow-hidden rounded-[9px] border border-border bg-foreground/1";

export const previewButton =
  "min-h-10 rounded-md text-muted-foreground hover:bg-foreground/5 hover:text-foreground data-popup-open:bg-foreground/5 data-popup-open:text-foreground";

export const field =
  "min-h-10 rounded-[7px] border border-input bg-foreground/3 text-foreground";

export function Toolbar(props: {
  title: string;
  children: JSX.Element;
  compact?: boolean;
}) {
  return (
    <div class="mb-3.5 flex min-h-10 items-center gap-1.75 text-muted-foreground panel-sm:mb-5 panel-sm:gap-2.5">
      <h3
        class={cn(
          "mr-auto font-heading text-[22px] leading-[1.1] font-[610] tracking-[-0.045em] text-foreground panel-sm:text-[28px]",
          props.compact && "max-[681px]:hidden",
        )}
      >
        {props.title}
      </h3>
      {props.children}
    </div>
  );
}

const badge =
  "grid size-5.5 place-items-center panel-xs:size-6.5 panel-sm:size-8";
export const serviceIcon = cn(
  badge,
  "rounded-[7px] bg-foreground/6 text-muted-foreground",
);

export function Avatar(props: { initials: string }) {
  return (
    <span
      aria-hidden="true"
      class={cn(
        badge,
        "rounded-full text-[10px] font-semibold panel-sm:text-xs/normal",
        props.initials === "LM"
          ? "bg-[#719eff36] text-[#b8d0ff] light:text-blue-900"
          : "bg-[#ffab5424] text-[#ffbd80] light:text-orange-900",
      )}
    >
      {props.initials}
    </span>
  );
}

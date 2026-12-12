import type { ReactNode } from "react";
import { cn } from "@/shared/lib/utils";

export const previewCard =
  "w-full overflow-hidden rounded-[9px] border border-border bg-[#ffffff03]";

export const previewButton =
  "min-h-10 rounded-md text-muted-foreground hover:bg-white/5 hover:text-foreground data-popup-open:bg-white/5 data-popup-open:text-foreground";

export const field =
  "min-h-10 rounded-[7px] border border-input bg-[#ffffff08] text-foreground";

export function Toolbar({
  title,
  children,
  compact = false,
}: {
  title: string;
  children: ReactNode;
  compact?: boolean;
}) {
  return (
    <div className="mb-3.5 flex min-h-10 items-center gap-1.75 text-muted-foreground panel-sm:mb-5 panel-sm:gap-2.5">
      <h3
        className={cn(
          "mr-auto font-heading text-[22px] leading-[1.1] font-[610] tracking-[-0.045em] text-foreground panel-sm:text-[28px]",
          compact && "max-[681px]:hidden",
        )}
      >
        {title}
      </h3>
      {children}
    </div>
  );
}

const badge =
  "grid size-5.5 place-items-center panel-xs:size-6.5 panel-sm:size-8";
export const serviceIcon = cn(
  badge,
  "rounded-[7px] bg-white/6 text-muted-foreground",
);

export function Avatar({ initials }: { initials: string }) {
  return (
    <span
      aria-hidden
      className={cn(
        badge,
        "rounded-full text-[10px] font-semibold panel-sm:text-xs/normal",
        initials === "LM"
          ? "bg-[#719eff36] text-[#b8d0ff]"
          : "bg-[#ffab5424] text-[#ffbd80]",
      )}
    >
      {initials}
    </span>
  );
}

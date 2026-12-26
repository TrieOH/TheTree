import { dynamic } from "@solidjs/web";
import { cn } from "@trieoh/ui-solid";
import type { Component } from "solid-js";
import CircleCheck from "~icons/lucide/circle-check";
import CircleHelp from "~icons/lucide/circle-help";
import CircleX from "~icons/lucide/circle-x";
import Clock from "~icons/lucide/clock-alert";
import type { Verdict } from "../model/verdict";

const tones: Record<
  Verdict["tone"],
  { icon: Component<{ class?: string }>; card: string; mark: string }
> = {
  success: {
    icon: CircleCheck,
    card: "border-success/35 bg-success/8",
    mark: "text-success",
  },
  warning: {
    icon: Clock,
    card: "border-warning/35 bg-warning/8",
    mark: "text-warning",
  },
  destructive: {
    icon: CircleX,
    card: "border-destructive/35 bg-destructive/8",
    mark: "text-destructive",
  },
  muted: {
    icon: CircleHelp,
    card: "border-border bg-card",
    mark: "text-muted-foreground",
  },
};

/** The answer in one glance, above the details. */
export function VerdictCard(props: { verdict: Verdict }) {
  const tone = () => tones[props.verdict.tone];
  const Icon = dynamic(() => tone().icon);
  return (
    <div
      role="status"
      class={cn("flex items-start gap-3 rounded-2xl border p-4", tone().card)}
    >
      <span class={cn("mt-px shrink-0 [&>svg]:size-5", tone().mark)}>
        <Icon />
      </span>
      <div class="min-w-0">
        <p class="font-heading text-sm leading-snug font-semibold">
          {props.verdict.title}
        </p>
        <p class="mt-0.5 text-[13px] leading-relaxed text-muted-foreground">
          {props.verdict.detail}
        </p>
      </div>
    </div>
  );
}

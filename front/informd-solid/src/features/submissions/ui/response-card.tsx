import { cn } from "@trieoh/ui-solid";
import Clock from "~icons/lucide/clock";
import Layers from "~icons/lucide/layers";
import Mail from "~icons/lucide/mail";
import type { FullStepI, SubmissionSummaryI } from "../model";

export interface ResponseCardProps {
  data: SubmissionSummaryI;
  steps: FullStepI[];
  isSelected: boolean;
  onClick: () => void;
}

export default function ResponseCard(props: ResponseCardProps) {
  const stepName = () => {
    const step = props.steps.find((s) => s.step.id === props.data.step_id);
    return step?.step.title ?? props.data.step_id;
  };

  return (
    <button
      type="button"
      onClick={() => props.onClick()}
      class={cn(
        "group relative flex w-full flex-col text-left md:flex-row md:items-center",
        "justify-between gap-3 md:gap-4 p-4 md:p-5 rounded-xl border transition-all cursor-pointer",
        props.isSelected
          ? "bg-secondary/10 border-secondary/30 shadow-sm ring-1 ring-secondary/20 md:bg-accent/5 md:border-accent/50 md:shadow-md md:ring-0"
          : "bg-card border-border hover:border-accent/50 hover:shadow-md hover:bg-accent/5",
      )}
    >
      {/* Main Info */}
      <div class="flex items-center gap-3 md:gap-4 flex-1 min-w-0">
        {/* Avatar - desktop only */}
        <div
          class={cn(
            "hidden md:flex shrink-0 w-12 h-12 rounded-full items-center justify-center text-base font-bold transition-colors",
            props.isSelected
              ? "bg-primary text-primary-foreground"
              : "bg-muted text-muted-foreground group-hover:bg-accent/20 group-hover:text-accent",
          )}
        >
          {props.data.responder.charAt(0).toUpperCase()}
        </div>

        <div class="min-w-0 flex-1 space-y-1">
          <div class="flex items-center gap-2">
            <Mail
              class={cn(
                "w-4 h-4 shrink-0",
                props.isSelected ? "text-secondary md:text-accent" : "text-muted-foreground",
              )}
            />
            <span class="text-sm font-semibold text-foreground truncate">
              {props.data.responder}
            </span>
          </div>

          <div class="flex flex-wrap items-center gap-x-4 gap-y-1">
            <div class="flex items-center gap-1.5 text-xs text-muted-foreground">
              <Clock class="w-3.5 h-3.5 shrink-0" />
              <span class="tabular-nums">
                {new Date(props.data.completed_at).toLocaleString(undefined, {
                  month: "short",
                  day: "numeric",
                  year: "numeric",
                  hour: "2-digit",
                  minute: "2-digit",
                })}
              </span>
            </div>

            <div class="flex items-center gap-1.5 text-xs">
              <Layers class="w-3.5 h-3.5 text-muted-foreground shrink-0" />
              <span
                class={cn(
                  "px-2 py-0.5 rounded-md font-medium border",
                  props.isSelected
                    ? "bg-secondary/20 border-secondary/30 text-secondary-foreground md:bg-muted md:border-border md:text-muted-foreground md:group-hover:border-accent/30 md:group-hover:text-accent"
                    : "bg-muted border-border text-muted-foreground group-hover:border-accent/30 group-hover:text-accent",
                )}
              >
                {stepName()}
              </span>
            </div>
          </div>
        </div>
      </div>
    </button>
  );
}

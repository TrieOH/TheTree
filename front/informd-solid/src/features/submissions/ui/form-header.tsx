import { Show } from "solid-js";
import Calendar from "~icons/lucide/calendar";
import Clock from "~icons/lucide/clock";
import type { FormI } from "@/features/forms/model";

export interface FormHeaderProps {
  form: FormI;
}

const formatDate = (value: string) =>
  new Date(value).toLocaleDateString(undefined, {
    day: "2-digit",
    month: "short",
    year: "numeric",
  });

export default function FormHeader(props: FormHeaderProps) {
  return (
    <div class="bg-card border-b border-border shadow-sm">
      <div class="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-3">
        <div class="flex justify-center items-center flex-wrap xs:justify-between! gap-2 text-sm">
          <Show when={props.form.opened_at}>
            {(openedAt) => (
              <div class="flex items-center gap-2">
                <div class="p-1.5 rounded-xs bg-primary/10 text-primary">
                  <Calendar class="w-4 h-4" />
                </div>
                <div class="flex items-center gap-1.5">
                  <span class="text-[10px] font-bold uppercase tracking-wider text-muted-foreground/80">
                    Opened
                  </span>
                  <span class="font-semibold text-foreground text-xs sm:text-sm">
                    {formatDate(openedAt())}
                  </span>
                </div>
              </div>
            )}
          </Show>

          <Show when={props.form.closed_at}>
            {(closedAt) => (
              <div class="flex items-center gap-2">
                <div class="p-1.5 rounded-xs bg-accent/10 text-accent">
                  <Clock class="w-4 h-4" />
                </div>
                <div class="flex items-center gap-1.5">
                  <span class="text-[10px] font-bold uppercase tracking-wider text-muted-foreground/80">
                    Closes
                  </span>
                  <span class="font-semibold text-foreground text-xs sm:text-sm">
                    {formatDate(closedAt())}
                  </span>
                </div>
              </div>
            )}
          </Show>
        </div>
      </div>
    </div>
  );
}

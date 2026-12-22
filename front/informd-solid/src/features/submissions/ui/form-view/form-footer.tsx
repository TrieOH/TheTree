import { cn } from "@trieoh/ui-solid";
import { Match, Show, Switch } from "solid-js";
import Check from "~icons/lucide/check";
import ChevronLeft from "~icons/lucide/chevron-left";
import ChevronRight from "~icons/lucide/chevron-right";

export interface FormFooterProps {
  showBack: boolean;
  isLastStep: boolean;
  submitting: boolean;
  onBack: () => void;
  onNext: () => void;
}

export function FormFooter(props: FormFooterProps) {
  return (
    <div class="flex items-center justify-between border-t border-border bg-card px-6 py-4">
      <div>
        <Show when={props.showBack}>
          <button
            type="button"
            onClick={() => props.onBack()}
            class="inline-flex items-center gap-1 rounded-md px-4 py-2 text-sm font-semibold text-muted-foreground transition hover:bg-muted hover:text-foreground"
          >
            <ChevronLeft class="size-4" />
            Back
          </button>
        </Show>
      </div>

      <button
        type="button"
        onClick={() => props.onNext()}
        disabled={props.submitting}
        class={cn(
          "inline-flex items-center gap-2 rounded-md bg-primary px-6 py-2 text-sm font-semibold text-primary-foreground transition",
          props.submitting ? "opacity-50 cursor-not-allowed" : "hover:bg-primary/90",
        )}
      >
        <Switch
          fallback={
            <>
              Next
              <ChevronRight class="size-4" />
            </>
          }
        >
          <Match when={props.submitting}>
            <span class="h-4 w-4 animate-spin rounded-full border-2 border-primary-foreground border-t-transparent" />
            Submitting...
          </Match>
          <Match when={props.isLastStep}>
            Submit
            <Check class="size-4" />
          </Match>
        </Switch>
      </button>
    </div>
  );
}

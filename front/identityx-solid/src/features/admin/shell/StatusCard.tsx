import type { JSX } from "@solidjs/web";
import { cn } from "@trieoh/ui-solid";

/** Centered card for a page that could not be shown. */
export function StatusCard(props: {
  icon: JSX.Element;
  /** The page does not exist for this person, rather than having failed. */
  missing?: boolean;
  title: string;
  description: JSX.Element;
  actions: JSX.Element;
}) {
  return (
    <div class="px-4">
      <div
        role="alert"
        class="mx-auto my-12 w-full max-w-md rounded-2xl border border-border bg-card p-6 text-center font-body text-foreground shadow-xs sm:p-8"
      >
        <span
          class={cn(
            "mx-auto mb-4 flex size-12 items-center justify-center rounded-xl border border-border bg-background [&>svg]:size-5",
            props.missing ? "text-muted-foreground" : "text-warning",
          )}
        >
          {props.icon}
        </span>
        <h1 class="font-heading text-lg font-semibold tracking-tight">
          {props.title}
        </h1>
        <p class="mt-1.5 text-xs leading-relaxed text-muted-foreground">
          {props.description}
        </p>
        <div class="mt-6 flex flex-wrap items-center justify-center gap-2">
          {props.actions}
        </div>
      </div>
    </div>
  );
}

export const statusLink =
  "inline-flex h-9 items-center gap-1.5 rounded-md border border-border bg-background px-4 text-sm font-medium text-foreground transition-colors hover:bg-muted pointer-coarse:min-h-11";

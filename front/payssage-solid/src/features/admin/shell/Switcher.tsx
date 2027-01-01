import { Button, Popover, buttonVariants, cn } from "@trieoh/ui-solid";
import type { JSX } from "@solidjs/web";
import { Show, type ParentProps } from "solid-js";
import Check from "~icons/lucide/check";
import ChevronDown from "~icons/lucide/chevron-down";

/** For the link under the options. */
export const switcherLink = cn(
  buttonVariants({ variant: "ghost" }),
  "w-full justify-start gap-2.5 px-2.5 font-normal text-muted-foreground",
);

/** What is open in the header, which lists the others next to it. */
export function Switcher(props: {
  ariaLabel: string;
  triggerLabel: string;
  trigger: JSX.Element;
  heading: string;
  triggerClass?: string;
  onOpenChange?: () => void;
  footer: (close: () => void) => JSX.Element;
  children: (close: () => void) => JSX.Element;
}) {
  return (
    <Popover
      ariaLabel={props.ariaLabel}
      align="start"
      width={288}
      class="p-1.5"
      onOpenChange={() => props.onOpenChange?.()}
      trigger={(trigger) => (
        <Button
          {...trigger}
          variant="ghost"
          aria-label={props.triggerLabel}
          class={cn(
            "min-w-0 shrink gap-2 px-2 aria-expanded:bg-muted sm:px-2.5",
            props.triggerClass,
          )}
        >
          {props.trigger}
          <ChevronDown class="size-3.5 shrink-0 text-muted-foreground" />
        </Button>
      )}
    >
      {(close) => (
        <>
          <p class="px-2.5 py-2 text-xs text-muted-foreground">
            {props.heading}
          </p>
          {props.children(close)}
          <div class="mt-1.5 border-t border-border pt-1.5">
            {props.footer(close)}
          </div>
        </>
      )}
    </Popover>
  );
}

export function SwitcherOption(
  props: ParentProps<{ selected: boolean; onSelect: () => void }>,
) {
  return (
    <Button
      variant="ghost"
      class="h-10 w-full justify-start gap-2.5 px-2.5 font-normal aria-pressed:font-medium"
      aria-pressed={props.selected ? "true" : "false"}
      onClick={() => props.onSelect()}
    >
      {props.children}
      <Show when={props.selected}>
        <Check class="ml-auto size-4 shrink-0 text-ink" />
      </Show>
    </Button>
  );
}

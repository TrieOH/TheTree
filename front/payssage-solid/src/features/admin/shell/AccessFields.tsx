import { Combobox, cn, type ComboboxProps } from "@trieoh/ui-solid";
import { Show } from "solid-js";

export const accessInput = {
  variant: "filled",
  shape: "soft",
  inputClass: "border-border focus:border-accent/70",
  // The red of the library is too dark to read on the dark theme.
  labelClass:
    "dark:peer-aria-invalid:text-destructive-foreground dark:peer-[[aria-invalid=true]:focus]:text-destructive-foreground",
} as const;

/** A select that looks like the `accessInput` fields next to it, empty or not. */
export function AccessSelect(
  props: Omit<ComboboxProps, "placeholder"> & {
    caption: string;
    required?: boolean;
  },
) {
  const chosen = () =>
    props.options.some((option) => option.value === props.value);
  return (
    <div class="relative">
      <Combobox
        {...props}
        aria-label={props["aria-label"] ?? props.caption}
        placeholder=""
        shape="soft"
        triggerClass="h-13 border-border bg-muted/40 px-3.5 pt-4 pb-1 hover:bg-muted/40 focus:border-accent/70 focus:bg-muted/60 focus-visible:ring-0 aria-expanded:border-accent/70 [&>svg]:-translate-y-1.5"
        dropdownClass="z-100"
      />
      <span
        aria-hidden="true"
        class={cn(
          "pointer-events-none absolute inset-s-3.5 transition-all duration-200 ease-out motion-reduce:transition-none",
          chosen()
            ? "top-1.5 text-[10px] font-semibold tracking-wider text-primary/70"
            : "top-3.5 text-[15px] text-muted-foreground",
        )}
      >
        {props.caption}
        <Show when={props.required}>
          <span class="ml-0.5 text-destructive dark:text-destructive-foreground">*</span>
        </Show>
      </span>
    </div>
  );
}

import { Combobox, type ComboboxProps } from "@trieoh/ui-solid";

export const accessInput = {
  variant: "filled",
  shape: "soft",
  inputClass: "border-border focus:border-accent/70",
} as const;

export function AccessSelect(props: ComboboxProps & { caption: string }) {
  return (
    <div class="relative">
      <Combobox
        {...props}
        shape="soft"
        triggerClass="h-13 border-border bg-muted/40 px-3.5 pt-4 pb-1 hover:bg-muted/40 focus:border-accent/70 focus:bg-muted/60 focus-visible:ring-0 aria-expanded:border-accent/70"
        dropdownClass="z-100"
      />
      <span
        aria-hidden="true"
        class="pointer-events-none absolute inset-s-3.5 top-1.5 text-[10px] font-semibold tracking-wider text-primary/70"
      >
        {props.caption}
      </span>
    </div>
  );
}

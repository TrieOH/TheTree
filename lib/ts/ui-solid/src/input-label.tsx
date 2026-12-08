import type { JSX } from "@solidjs/web";
import { Input, type InputProps } from "./input";
import { cn } from "./lib/cn";

export type InputLabelVariant =
  | "underline"
  | "outlined"
  | "outlined-top"
  | "outlined-contained";

export interface InputLabelProps extends InputProps {
  label: JSX.Element;
  /** Classes for the visible label text. */
  labelClass?: string;
  /** Classes for the input itself. `class` styles the outer label. */
  inputClass?: string;
  /** `outlined` moves the label into the border on focus or when filled. */
  variant?: InputLabelVariant;
}

const inputClasses: Record<InputLabelVariant, string> = {
  underline:
    "h-16 rounded-b-none border-0 border-b border-input bg-transparent pt-6 pb-2 enabled:hover:bg-muted enabled:focus:bg-muted focus:shadow-[inset_0_-1px_var(--primary)] aria-invalid:focus:shadow-[inset_0_-1px_var(--destructive)]",
  outlined:
    "h-12 placeholder:opacity-0 focus:placeholder:opacity-100",
  "outlined-top": "order-2 h-12",
  "outlined-contained": "h-16 pt-6 pb-2",
};

const labelClasses: Record<InputLabelVariant, string> = {
  underline: "pointer-events-none absolute start-3 top-2 text-xs",
  outlined:
    "pointer-events-none absolute start-2.5 top-0 -translate-y-1/2 bg-background px-0.5 text-xs transition-[top,color,font-size] motion-reduce:transition-none peer-[:placeholder-shown:not(:focus)]:top-1/2 peer-[:placeholder-shown:not(:focus)]:bg-transparent peer-[:placeholder-shown:not(:focus)]:text-sm",
  "outlined-top": "order-1 text-xs",
  "outlined-contained": "pointer-events-none absolute start-3 top-2 text-xs",
};

export function InputLabel(props: InputLabelProps) {
  const variant = () => props.variant ?? "outlined";

  return (
    <label for={props.id} class={cn("relative flex w-full flex-col gap-1", props.class)}>
      <Input
        {...props}
        shape={props.shape ?? "soft"}
        placeholder={variant() === "outlined" ? props.placeholder || " " : props.placeholder}
        class={cn(
          "peer shadow-none focus:border-primary focus-visible:ring-0 focus-visible:ring-offset-0 aria-invalid:border-destructive aria-invalid:focus:border-destructive",
          variant() !== "underline" &&
            "focus:inset-ring-1 focus:inset-ring-primary aria-invalid:focus:inset-ring-destructive",
          inputClasses[variant()],
          props.inputClass,
        )}
      />
      <span
        class={cn(
          "font-medium text-muted-foreground peer-focus:text-primary peer-aria-invalid:text-destructive peer-disabled:opacity-50",
          labelClasses[variant()],
          props.labelClass,
        )}
      >
        {props.label}
      </span>
    </label>
  );
}

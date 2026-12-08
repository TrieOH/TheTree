import type { JSX } from "@solidjs/web";
import { createUniqueId } from "solid-js";
import { Input, type InputProps, underlineFieldClass } from "./input";
import { cn } from "./lib/cn";
import { shapeClass } from "./lib/shape";

export type InputLabelVariant =
  | "underline"
  | "outlined"
  | "outlined-top"
  | "outlined-contained";

export interface InputLabelProps extends InputProps {
  label: JSX.Element;
  /** Classes for the visible label text. */
  labelClass?: string;
  /** Classes for the input itself. `class` styles the wrapper. */
  inputClass?: string;
  /** `outlined` moves the label into the border on focus or when filled. */
  variant?: InputLabelVariant;
}

const inputClasses: Record<InputLabelVariant, string> = {
  underline:
    cn(underlineFieldClass, "h-10 rounded-none py-2"),
  outlined:
    "h-12 placeholder:opacity-0 focus:placeholder:opacity-100",
  "outlined-top": "order-2 h-12",
  "outlined-contained": "h-16 pt-6 pb-2",
};

const labelClasses: Record<InputLabelVariant, string> = {
  underline: "absolute inset-x-0 top-0 h-6 px-3 pt-2 text-xs",
  outlined:
    "absolute start-2.5 top-0 -translate-y-1/2 bg-background px-0.5 text-xs transition-[top,color,font-size] motion-reduce:transition-none peer-[:placeholder-shown:not(:focus)]:top-1/2 peer-[:placeholder-shown:not(:focus)]:bg-transparent peer-[:placeholder-shown:not(:focus)]:text-sm",
  "outlined-top": "order-1 text-xs",
  "outlined-contained": "absolute start-3 top-2 text-xs",
};

export function InputLabel(props: InputLabelProps) {
  const variant = () => props.variant ?? "outlined";
  const generatedId = createUniqueId();
  const id = () => props.id ?? generatedId;

  return (
    <div
      class={cn(
        "relative flex w-full flex-col gap-1",
        variant() === "underline" && [
          "h-fit pt-6 transition-colors hover:[&:has(>input:enabled:hover):not(:has(>label:hover))]:bg-muted",
          shapeClass(props.shape ?? "soft"),
          "rounded-b-none",
        ],
        props.class,
      )}
    >
      <Input
        {...props}
        id={id()}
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
      <label
        for={id()}
        class={cn(
          "font-medium text-muted-foreground peer-focus:text-primary peer-aria-invalid:text-destructive peer-disabled:opacity-50",
          labelClasses[variant()],
          props.labelClass,
        )}
      >
        {props.label}
      </label>
    </div>
  );
}

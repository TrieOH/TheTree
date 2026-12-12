import type { JSX } from "@solidjs/web";
import { Show, createUniqueId } from "solid-js";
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
  /** Optional control inside the trailing edge of the field. */
  endAdornment?: JSX.Element;
  /** Classes for the visible label text. */
  labelClass?: string;
  /** Classes for the input itself. `class` styles the wrapper. */
  inputClass?: string;
  /** `outlined` moves the label into the border on focus or when filled. */
  variant?: InputLabelVariant;
  /** Validation message under the field. Marks it invalid and wires `aria-describedby`. */
  error?: string;
  /** Help text under the field, replaced by `error` while there is one. */
  hint?: JSX.Element;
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

/** Date and time fields always show a mask, so their label never sits inside as a placeholder. */
const alwaysFloatedLabel =
  "peer-[:placeholder-shown:not(:focus)]:top-0 peer-[:placeholder-shown:not(:focus)]:bg-background peer-[:placeholder-shown:not(:focus)]:text-xs";

export function InputLabel(props: InputLabelProps) {
  const alwaysFloated = () =>
    variant() === "outlined" &&
    (props.type === "date" ||
      props.type === "time" ||
      props.type === "datetime-local");
  const variant = () => props.variant ?? "outlined";
  const generatedId = createUniqueId();
  const id = () => props.id ?? generatedId;
  const errorId = () => `${id()}-error`;
  const hintId = () => `${id()}-hint`;
  const describedBy = () =>
    [
      props["aria-describedby"],
      props.error ? errorId() : props.hint ? hintId() : undefined,
    ]
      .filter(Boolean)
      .join(" ") || undefined;

  return (
    <div class={cn("flex w-full flex-col gap-1.5", props.class)}>
      <div
        class={cn(
          "relative flex w-full flex-col gap-1",
          variant() === "underline" && [
            "h-fit pt-6 transition-colors hover:[&:has(>input:enabled:hover):not(:has(>label:hover))]:bg-muted",
            shapeClass(props.shape ?? "soft"),
            "rounded-b-none",
          ],
        )}
      >
        <Input
          {...props}
          id={id()}
          shape={props.shape ?? "soft"}
          aria-invalid={props.error ? true : props["aria-invalid"]}
          aria-describedby={describedBy()}
          placeholder={variant() === "outlined" ? props.placeholder || " " : props.placeholder}
          class={cn(
            "peer shadow-none focus:border-primary focus-visible:ring-0 focus-visible:ring-offset-0 aria-invalid:border-destructive aria-invalid:focus:border-destructive",
            variant() !== "underline" &&
              "focus:inset-ring-1 focus:inset-ring-primary aria-invalid:focus:inset-ring-destructive",
            inputClasses[variant()],
            props.endAdornment && "pe-12",
            props.inputClass,
          )}
        />
        <label
          for={id()}
          class={cn(
            "font-medium text-muted-foreground peer-focus:text-primary peer-aria-invalid:text-destructive peer-disabled:opacity-50",
            labelClasses[variant()],
            alwaysFloated() && alwaysFloatedLabel,
            props.labelClass,
          )}
        >
          {props.label}
          <Show when={props.required}>
            <span aria-hidden="true" class="ml-0.5 text-destructive">
              *
            </span>
          </Show>
        </label>
        <Show when={props.endAdornment}>
          <div class={cn("absolute end-1 flex items-center", variant() === "outlined-top" ? "bottom-0 h-12" : variant() === "underline" ? "bottom-0 h-10" : "inset-y-0")}>
            {props.endAdornment}
          </div>
        </Show>
      </div>
      <Show
        when={props.error}
        fallback={
          <Show when={props.hint}>
            <p id={hintId()} class="text-xs text-muted-foreground">
              {props.hint}
            </p>
          </Show>
        }
      >
        <p
          id={errorId()}
          role="alert"
          class="border-l-2 border-destructive pl-2 text-xs font-medium text-foreground"
        >
          {props.error}
        </p>
      </Show>
    </div>
  );
}

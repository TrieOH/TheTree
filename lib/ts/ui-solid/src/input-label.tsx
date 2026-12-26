import type { JSX } from "@solidjs/web";
import { Show, createUniqueId } from "solid-js";
import { Input, type InputProps, underlineFieldClass } from "./input";
import { cn } from "./lib/cn";
import { controlHeight } from "./lib/control";
import { shapeClass } from "./lib/shape";

export type InputLabelVariant =
  | "underline"
  | "outlined"
  | "outlined-top"
  | "outlined-contained"
  | "filled";

export interface InputLabelProps extends InputProps {
  label: JSX.Element;
  /** Optional control inside the trailing edge of the field. */
  endAdornment?: JSX.Element;
  /** Classes for the visible label text. */
  labelClass?: string;
  /** Classes for the input itself. `class` styles the wrapper. */
  inputClass?: string;
  /** `outlined` moves the label into the border; `filled` floats it inside a tinted field. */
  variant?: InputLabelVariant;
  /** Validation message under the field. Marks it invalid and wires `aria-describedby`. */
  error?: string;
  /** Help text under the field, replaced by `error` while there is one. */
  hint?: JSX.Element;
}

const inputClasses: Record<InputLabelVariant, string> = {
  underline: cn(underlineFieldClass, controlHeight.lg, "rounded-none py-2"),
  outlined: "h-12 placeholder:opacity-0 focus:placeholder:opacity-100",
  "outlined-top": "order-2 h-12",
  "outlined-contained": "h-16 pt-6 pb-2",
  filled:
    "h-13 border-secondary/20 bg-muted/40 px-3.5 pt-4 pb-1 selection:bg-primary/20 selection:text-foreground outline-none transition-[background-color,border-color,box-shadow] duration-200 placeholder:text-transparent focus:bg-muted/60 focus-visible:ring-0 focus-visible:ring-offset-0 aria-invalid:border-destructive/50 aria-invalid:bg-destructive/5 aria-invalid:ring-1 aria-invalid:ring-destructive/20 aria-invalid:focus:bg-destructive/5 aria-invalid:focus-visible:ring-1 aria-invalid:focus-visible:ring-destructive/20",
};

/** Sits inside an empty field like a placeholder, and moves up once it has text or focus. */
export const filledLabelClass =
  "pointer-events-none absolute start-3.5 top-1.5 text-[10px] font-semibold tracking-wider text-primary/70 transition-all duration-200 ease-out motion-reduce:transition-none peer-[:placeholder-shown:not(:focus)]:top-3.5 peer-[:placeholder-shown:not(:focus)]:text-[15px] peer-[:placeholder-shown:not(:focus)]:font-normal peer-[:placeholder-shown:not(:focus)]:tracking-normal peer-[:placeholder-shown:not(:focus)]:text-muted-foreground peer-focus:top-1.5 peer-focus:text-[10px] peer-focus:font-semibold peer-focus:tracking-wider peer-focus:text-primary/70 peer-aria-invalid:text-destructive/80 peer-[[aria-invalid=true]:focus]:text-destructive/80 peer-[[aria-invalid=true]:placeholder-shown:not(:focus)]:text-muted-foreground";

const labelClasses: Record<InputLabelVariant, string> = {
  underline: "absolute inset-x-0 top-0 h-6 px-3 pt-2 text-xs",
  outlined:
    "absolute start-2.5 top-0 -translate-y-1/2 bg-background px-0.5 text-xs transition-[top,color,font-size] motion-reduce:transition-none peer-[:placeholder-shown:not(:focus)]:top-1/2 peer-[:placeholder-shown:not(:focus)]:bg-transparent peer-[:placeholder-shown:not(:focus)]:text-sm",
  "outlined-top": "order-1 text-xs",
  "outlined-contained": "absolute start-3 top-2 text-xs",
  filled: filledLabelClass,
};

/** Date and time fields always show a mask, so their label never sits inside as a placeholder. */
const alwaysFloatedLabel: Partial<Record<InputLabelVariant, string>> = {
  outlined:
    "peer-[:placeholder-shown:not(:focus)]:top-0 peer-[:placeholder-shown:not(:focus)]:bg-background peer-[:placeholder-shown:not(:focus)]:text-xs",
  filled:
    "peer-[:placeholder-shown:not(:focus)]:top-1.5 peer-[:placeholder-shown:not(:focus)]:text-[10px] peer-[:placeholder-shown:not(:focus)]:font-semibold peer-[:placeholder-shown:not(:focus)]:tracking-wider",
};

export function InputLabel(props: InputLabelProps) {
  const variant = () => props.variant ?? "outlined";
  const isFloating = () => variant() === "outlined" || variant() === "filled";
  const alwaysFloated = () =>
    isFloating() &&
    (props.type === "date" ||
      props.type === "time" ||
      props.type === "datetime-local");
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
          shape={props.shape ?? (variant() === "filled" ? "subtle" : "soft")}
          aria-invalid={props.error ? true : props["aria-invalid"]}
          aria-describedby={describedBy()}
          placeholder={isFloating() ? props.placeholder || " " : props.placeholder}
          class={cn(
            "peer shadow-none",
            variant() !== "filled" &&
              "focus:border-primary focus-visible:ring-0 focus-visible:ring-offset-0 aria-invalid:border-destructive aria-invalid:focus:border-destructive",
            variant() !== "underline" &&
              variant() !== "filled" &&
              "focus:inset-ring-1 focus:inset-ring-primary aria-invalid:focus:inset-ring-destructive",
            inputClasses[variant()],
            props.endAdornment && "pe-12",
            props.inputClass,
          )}
        />
        <label
          for={id()}
          class={cn(
            "peer-disabled:opacity-50",
            variant() !== "filled" &&
              "font-medium text-muted-foreground peer-focus:text-primary peer-aria-invalid:text-destructive",
            labelClasses[variant()],
            alwaysFloated() && alwaysFloatedLabel[variant()],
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
          <div class={cn("absolute end-1 flex items-center", variant() === "outlined-top" ? "bottom-0 h-12" : variant() === "underline" ? cn("bottom-0", controlHeight.lg) : "inset-y-0")}>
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

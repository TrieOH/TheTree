import type { JSX } from "@solidjs/web";
import { Show, createUniqueId } from "solid-js";
import { Textarea, type TextareaProps } from "./input";
import { filledLabelClass } from "./input-label";
import { cn } from "./lib/cn";
import { shapeClass } from "./lib/shape";

export interface TextareaLabelProps extends Omit<TextareaProps, "showCount"> {
  label: JSX.Element;
  /** Validation message under the field. Marks it invalid and wires `aria-describedby`. */
  error?: string;
  /** Help text under the field, replaced by `error` while there is one. */
  hint?: JSX.Element;
}

/** A field of many lines that looks like the `filled` `InputLabel` next to it. */
export function TextareaLabel(props: TextareaLabelProps) {
  const id = createUniqueId();
  const messageId = `${id}-message`;
  return (
    <div class={cn("flex w-full flex-col gap-1.5", props.class)}>
      {/* The box holds the padding, so scrolled text never runs under the label. */}
      <label
        class={cn(
          "relative block cursor-text border border-border bg-muted/40 pt-6 transition-colors focus-within:border-accent/70 focus-within:bg-muted/60",
          props.error && "border-destructive/50 bg-destructive/5",
          shapeClass(props.shape ?? "soft"),
        )}
      >
        <Textarea
          {...props}
          id={props.id ?? id}
          showCount={false}
          aria-invalid={props.error ? true : props["aria-invalid"]}
          aria-describedby={
            props.error || props.hint ? messageId : props["aria-describedby"]
          }
          placeholder={props.placeholder || " "}
          class="peer block h-auto min-h-0 rounded-none border-0 bg-transparent px-3.5 pt-0 pb-3 shadow-none placeholder:text-transparent focus:placeholder:text-muted-foreground focus-visible:ring-0 focus-visible:ring-offset-0"
        />
        <span class={cn(filledLabelClass, "-mt-px -ml-px")}>
          {props.label}
          <Show when={props.required}>
            <span aria-hidden="true" class="ml-0.5 text-destructive">
              *
            </span>
          </Show>
        </span>
      </label>
      <Show when={props.error || props.hint}>
        <p
          id={messageId}
          role={props.error ? "alert" : undefined}
          class={
            props.error
              ? "border-l-2 border-destructive pl-2 text-xs font-medium text-foreground"
              : "text-xs text-muted-foreground"
          }
        >
          {props.error || props.hint}
        </p>
      </Show>
    </div>
  );
}

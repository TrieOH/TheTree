import CheckIcon from "~icons/lucide/check";
import CopyIcon from "~icons/lucide/copy";
import { createSignal, onCleanup } from "solid-js";
import { Button } from "./button";
import { cn } from "./lib/cn";
import { controlSquare } from "./lib/control";
import { type Shape } from "./lib/shape";
import { toast } from "./toast";

export interface CopyButtonProps {
  /** Text to copy; a function is read only when clicked. */
  text: string | (() => string);
  label?: string;
  copiedLabel?: string;
  size?: "sm" | "md";
  shape?: Shape;
  onCopied?: (text: string) => void;
  onError?: (error: unknown) => void;
  class?: string;
}

const sizes = {
  sm: { button: controlSquare.xs, icon: "size-3.5" },
  md: { button: controlSquare.sm, icon: "size-4" },
};

/** Copies to the clipboard and shows a check for a moment. */
export function CopyButton(props: CopyButtonProps) {
  const [copied, setCopied] = createSignal(false, { name: "copied" });
  let timer: ReturnType<typeof setTimeout> | undefined;
  onCleanup(() => clearTimeout(timer));
  const size = () => sizes[props.size ?? "md"];
  const label = () =>
    copied() ? (props.copiedLabel ?? "Copiado") : (props.label ?? "Copiar");
  const copy = async () => {
    const text = typeof props.text === "function" ? props.text() : props.text;
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      clearTimeout(timer);
      timer = setTimeout(() => setCopied(false), 1500);
      if (props.onCopied) props.onCopied(text);
      else toast.success(props.copiedLabel ?? "Copiado");
    } catch (error) {
      props.onError?.(error);
    }
  };
  return (
    <Button
      variant="ghost"
      size="icon"
      shape={props.shape}
      onClick={copy}
      aria-label={label()}
      title={label()}
      class={cn(
        "touch-target shrink-0 bg-transparent text-muted-foreground hover:bg-transparent hover:text-accent active:bg-transparent",
        size().button,
        props.class,
      )}
    >
      {copied() ? (
        <CheckIcon class={size().icon} aria-hidden="true" />
      ) : (
        <CopyIcon class={size().icon} aria-hidden="true" />
      )}
    </Button>
  );
}

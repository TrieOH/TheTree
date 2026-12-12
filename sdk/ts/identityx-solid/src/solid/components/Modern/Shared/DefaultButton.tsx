import { Button, cn } from "@trieoh/ui-solid/auth";
import type { ParentProps } from "solid-js";
import { useAuthUI } from "./ui";

export interface ButtonProps extends ParentProps {
  variant?:
    "default" | "destructive" | "outline" | "secondary" | "ghost" | "link";
  size?: "default" | "sm" | "lg" | "icon";
  class?: string;
  type?: "button" | "submit";
  disabled?: boolean;
  onClick?: (event: MouseEvent) => void;
}

export function DefaultButton(props: ButtonProps) {
  const ui = useAuthUI();
  return (
    <Button
      type={props.type ?? "button"}
      disabled={props.disabled}
      onClick={props.onClick}
      size={props.size === "default" ? "md" : props.size}
      variant={props.variant === "secondary" ? "outline" : props.variant}
      class={cn(
        !props.size && (ui.compact ? "min-h-10" : "min-h-11"),
        props.variant === "secondary" &&
          "bg-secondary text-secondary-foreground",
        props.variant === "outline" &&
          "border-input bg-card text-foreground hover:bg-foreground/6",
        props.class,
      )}
    >
      {props.children}
    </Button>
  );
}

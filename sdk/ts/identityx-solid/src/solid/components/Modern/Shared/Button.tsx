import { createComponent } from "solid-js";
import { DefaultButton, type ButtonProps } from "./DefaultButton";
import { useAuthUI } from "./ui";

export type { ButtonProps };

export function Button(props: ButtonProps) {
  const ui = useAuthUI();
  return createComponent(ui.components.Button ?? DefaultButton, props);
}

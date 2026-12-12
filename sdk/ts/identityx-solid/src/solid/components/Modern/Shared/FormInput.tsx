import { createComponent } from "solid-js";
import { DefaultFormInput, type FormInputProps } from "./DefaultFormInput";
import { useAuthUI } from "./ui";

export type { FormInputProps };

/** Resolves to the `Input` override from `AuthUIProvider` / `ModernAuth components`, if any. */
export function FormInput(props: FormInputProps) {
  const ui = useAuthUI();
  return createComponent(ui.components.Input ?? DefaultFormInput, props);
}

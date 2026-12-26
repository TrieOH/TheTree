export interface FormErrorProps {
  message?: string;
  class?: string;
  id?: string;
}
export function FormError(props: FormErrorProps) {
  return (
    <Show when={props.message}>
      <p
        id={props.id}
        class={`mt-1.5 border-l-2 border-destructive pl-2 text-xs font-medium text-foreground ${props.class ?? ""}`}
      >
        {props.message}
      </p>
    </Show>
  );
}
import { Show } from "solid-js";

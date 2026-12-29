import { CopyButton } from "@trieoh/ui-solid";
import { Show, type ParentProps } from "solid-js";

/** One line of a `<dl>`: a name, and what it is at the end. */
export function Fact(props: ParentProps<{ label: string; copy?: string }>) {
  return (
    <div class="flex min-h-9 items-center justify-between gap-4 text-sm">
      <dt class="shrink-0 text-muted-foreground">{props.label}</dt>
      <dd class="flex min-w-0 items-center gap-1 text-right">
        <span class="min-w-0 truncate">{props.children}</span>
        <Show when={props.copy}>
          {(text) => (
            <CopyButton
              size="sm"
              text={text()}
              label={`Copiar ${props.label.toLowerCase()}`}
            />
          )}
        </Show>
      </dd>
    </div>
  );
}

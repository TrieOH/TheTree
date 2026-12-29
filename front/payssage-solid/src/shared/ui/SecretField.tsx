import { Button, CopyButton } from "@trieoh/ui-solid";
import { createSignal } from "solid-js";
import Eye from "~icons/lucide/eye";
import EyeOff from "~icons/lucide/eye-off";

/** A secret to copy. It stays covered until someone asks to see it. */
export function SecretField(props: {
  value: string;
  label: string;
  /** Uncovered from the start, for one that is only shown now. */
  shown?: boolean;
}) {
  const [open, setOpen] = createSignal(false);
  const visible = () => props.shown || open();
  return (
    <div class="flex min-w-0 items-center gap-1 rounded-lg border border-border bg-code py-1 pr-1 pl-3">
      <code
        aria-label={visible() ? props.label : `${props.label}, coberto`}
        class="min-w-0 flex-1 truncate font-mono text-[13px] select-all"
      >
        {visible() ? props.value : "•".repeat(28)}
      </code>
      {props.shown ? null : (
        <Button
          size="icon"
          variant="ghost"
          aria-label={visible() ? "Cobrir" : "Mostrar"}
          onClick={() => setOpen((value) => !value)}
        >
          {visible() ? <EyeOff class="size-4" /> : <Eye class="size-4" />}
        </Button>
      )}
      <CopyButton text={() => props.value} label={`Copiar ${props.label.toLowerCase()}`} />
    </div>
  );
}

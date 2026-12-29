import { Button, cn, Dialog } from "@trieoh/ui-solid";
import type { JSX } from "@solidjs/web";
import { createUniqueId, Show, type ParentProps } from "solid-js";

/** A small form in a dialog, which can't be closed while it is being sent. */
export function FormDialog(
  props: ParentProps<{
    title: string;
    description: string;
    icon: JSX.Element;
    submitLabel: string;
    pendingLabel: string;
    pending: boolean;
    disabled?: boolean;
    /** What went wrong, said below the fields. */
    error?: string;
    /** Takes something away, so it is told apart from the others. */
    danger?: boolean;
    close: () => void;
    onSubmit: (form: HTMLFormElement) => void;
  }>,
) {
  const formId = createUniqueId();
  return (
    <Dialog
      open
      role={props.danger ? "alertdialog" : undefined}
      class="sm:max-w-115"
      title={
        <span class="flex items-center gap-3 font-heading text-xl tracking-tight">
          <span
            class={cn(
              "grid size-9 shrink-0 place-items-center rounded-lg border [&_svg]:size-5",
              props.danger
                ? "border-destructive/30 bg-destructive/10 text-destructive dark:text-destructive-foreground"
                : "border-accent/20 bg-accent/10 text-ink",
            )}
          >
            {props.icon}
          </span>
          {props.title}
        </span>
      }
      description={props.description}
      preventClose={props.pending}
      closable={!props.pending}
      onOpenChange={(open) => {
        if (!open && !props.pending) props.close();
      }}
      footer={
        <>
          <Button
            variant="ghost"
            onClick={() => props.close()}
            disabled={props.pending}
          >
            Cancelar
          </Button>
          <Button
            type="submit"
            variant={props.danger ? "destructive" : "default"}
            form={formId}
            disabled={props.pending || props.disabled}
          >
            {props.pending ? props.pendingLabel : props.submitLabel}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        novalidate
        class="space-y-4 text-sm"
        onSubmit={(event) => {
          event.preventDefault();
          if (!props.pending) props.onSubmit(event.currentTarget);
        }}
      >
        {props.children}
        <Show when={props.error}>
          <p
            role="alert"
            class="border-l-2 border-destructive pl-2 text-[13px] font-medium"
          >
            {props.error}
          </p>
        </Show>
      </form>
    </Dialog>
  );
}

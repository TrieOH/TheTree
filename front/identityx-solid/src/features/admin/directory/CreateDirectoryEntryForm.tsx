import { Button, Dialog, InputLabel } from "@trieoh/ui-solid";
import { createSignal, createUniqueId, type ParentProps } from "solid-js";
import type { JSX } from "@solidjs/web";
import { value } from "../shell/Settings";

function suggestSlug(name: string) {
  return name
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .slice(0, 32)
    .replace(/^-|-$/g, "");
}

export function CreateDirectoryEntryForm(props: ParentProps<{
  title: string;
  description: string;
  icon: JSX.Element;
  submitLabel: string;
  identifierLabel: string;
  maxIdentifierLength?: number;
  validateIdentifier: (value: string) => string | undefined;
  close: () => void;
  onSubmit: (fields: { name: string; identifier: string; data: FormData }) => Promise<boolean>;
}>) {
  const formId = createUniqueId();
  const [saving, setSaving] = createSignal(false);
  const [submitted, setSubmitted] = createSignal(false);
  const [name, setName] = createSignal("");
  const [customSlug, setCustomSlug] = createSignal<string>();
  const slug = () => customSlug() ?? suggestSlug(name());
  const nameError = () =>
    submitted() && name().trim().length < 3 ? "Enter at least 3 characters." : undefined;
  const slugError = () => submitted() ? props.validateIdentifier(slug().trim()) : undefined;
  const control = {
    variant: "filled",
    shape: "soft",
    inputClass: "border-border focus:border-accent/70",
  } as const;

  async function submit(form: HTMLFormElement) {
    if (saving()) return;
    setSubmitted(true);
    if (nameError() || slugError()) return;

    const data = new FormData(form);
    setSaving(true);
    try {
      if (await props.onSubmit({ name: value(data, "name"), identifier: value(data, "slug"), data })) {
        props.close();
      }
    } finally {
      setSaving(false);
    }
  }

  return (
    <Dialog
      open
      class="font-body sm:max-w-115"
      title={
        <span class="flex items-center gap-3 font-heading text-xl tracking-tight">
          <span class="grid size-9 place-items-center rounded-lg border border-accent/20 bg-accent/10 text-accent">
            {props.icon}
          </span>
          {props.title}
        </span>
      }
      description={props.description}
      preventClose={saving()}
      onOpenChange={(open) => {
        if (!open && !saving()) props.close();
      }}
      footer={
        <>
          <Button variant="ghost" disabled={saving()} onClick={props.close}>Cancel</Button>
          <Button type="submit" form={formId} disabled={saving()}>
            {saving() ? "Creating…" : props.submitLabel}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        novalidate
        class="space-y-5 text-sm"
        onSubmit={(e) => {
          e.preventDefault();
          void submit(e.currentTarget);
        }}
      >
        <InputLabel
          {...control}
          name="name"
          label="Name"
          required
          disabled={saving()}
          value={name()}
          error={nameError()}
          onInput={(e) => setName(e.currentTarget.value)}
        />
        <InputLabel
          {...control}
          name="slug"
          label={props.identifierLabel}
          required
          autocomplete="off"
          disabled={saving()}
          maxlength={props.maxIdentifierLength}
          value={slug()}
          error={slugError()}
          hint="Suggested from the name. You can edit it here."
          onInput={(e) => setCustomSlug(e.currentTarget.value)}
        />
        <fieldset disabled={saving()}>{props.children}</fieldset>
      </form>
    </Dialog>
  );
}

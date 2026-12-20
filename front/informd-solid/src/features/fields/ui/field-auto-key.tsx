import type { FormModalContextValue } from "@/widgets/modal/form-modal";

/** "Data de Nascimento" -> "data_de_nascimento" */
export function toFieldKey(title: string): string {
  return title
    .toLowerCase()
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/[^a-z0-9]+/g, "_")
    .replace(/^_+|_+$/g, "");
}

/**
 * `onFieldChange` handler for field FormModals: keeps `key` derived from
 * `title` until the user edits the key by hand.
 */
export function deriveFieldKey(path: string, value: unknown, form: FormModalContextValue) {
  if (path === "title" && !form.isDirty("key")) form.setValue("key", toFieldKey(String(value ?? "")));
}

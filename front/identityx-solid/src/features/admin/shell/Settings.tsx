import { assertDataResponse } from "@/shared/lib/api-response";
import { handlePattern } from "@/features/profiles/api/handle";
import { checkHandleAvailability } from "@trieoh/identityx-api";
import {
  Button,
  InputLabel,
  type InputLabelProps,
  toast,
} from "@trieoh/ui-solid";
import type { JSX } from "@solidjs/web";
import { createSignal, Show, type ParentProps } from "solid-js";
import Save from "~icons/lucide/save";
import { accessInput } from "./AccessFields";
import { httpMessage, httpStatus } from "./errors";

export const handleHelp =
  "Use 2–39 lowercase letters, digits, _ or -. Start and end with a letter or digit.";

export async function checkHandle(handle: string) {
  if (!handlePattern.test(handle)) {
    toast.error(handleHelp);
    return false;
  }
  const response = await checkHandleAvailability(handle);
  assertDataResponse(response);
  if (!response.data.available) toast.error("This username is unavailable.");
  return response.data.available;
}

export const value = (data: FormData, key: string) =>
  String(data.get(key) ?? "").trim();

export function Field(props: {
  name: string;
  label: string;
  initial?: unknown;
  type?: InputLabelProps["type"];
  required?: boolean;
  max?: number;
  placeholder?: string;
  hint?: JSX.Element;
}) {
  return (
    <InputLabel
      {...accessInput}
      name={props.name}
      label={props.label}
      type={props.type ?? "text"}
      placeholder={props.placeholder}
      hint={props.hint}
      value={String(props.initial ?? "")}
      required={props.required}
      maxlength={props.max}
      minlength={props.type === "password" ? 8 : undefined}
    />
  );
}

export function SettingsForm(
  props: ParentProps<{
    title: string;
    inline?: boolean;
    description?: string;
    onSave?: (data: FormData) => Promise<void>;
    action?: string;
    danger?: boolean;
    disabled?: boolean;
    /** Quieter action on the left of the footer, like removing what was saved. */
    secondaryAction?: JSX.Element;
  }>,
) {
  const [busy, setBusy] = createSignal(false);

  async function save(form: HTMLFormElement) {
    if (!props.onSave || busy() || props.disabled) return;
    setBusy(true);
    try {
      await props.onSave(new FormData(form));
    } catch (e) {
      toast.error(
        httpStatus(e) === 404
          ? "Not found or no access."
          : (httpMessage(e) ??
              "Could not complete this action. Please try again."),
      );
    } finally {
      setBusy(false);
    }
  }

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        void save(event.currentTarget);
      }}
      aria-label={props.title}
      class={
        props.inline
          ? "px-5 pt-4 pb-5 text-sm"
          : "overflow-hidden rounded-2xl border border-border bg-card text-sm"
      }
    >
      <div
        class={
          props.inline ? "sr-only" : "border-b border-border px-4 py-4 sm:px-5"
        }
      >
        <h2 class="font-heading text-sm font-semibold tracking-tight text-foreground">
          {props.title}
        </h2>
        <Show when={props.description}>
          <p class="mt-0.5 text-xs text-muted-foreground">
            {props.description}
          </p>
        </Show>
      </div>

      <Show when={props.children}>
        <div class={props.inline ? "space-y-3" : "space-y-4 p-4 sm:p-5"}>
          {props.children}
        </div>
      </Show>

      <Show when={props.onSave}>
        <div
          class={
            props.inline
              ? "mt-4 flex justify-end"
              : "flex flex-wrap items-center justify-end gap-2 border-t border-border px-4 py-3 sm:px-5"
          }
        >
          <Show when={props.secondaryAction}>
            <div class="mr-auto">{props.secondaryAction}</div>
          </Show>
          <Button
            variant={props.danger ? "destructive" : "default"}
            disabled={busy() || props.disabled}
            type="submit"
          >
            <Show when={!props.danger && !props.action}>
              <Save class="size-3.5" aria-hidden="true" />
            </Show>
            {busy() ? "Saving…" : (props.action ?? "Save changes")}
          </Button>
        </div>
      </Show>
    </form>
  );
}

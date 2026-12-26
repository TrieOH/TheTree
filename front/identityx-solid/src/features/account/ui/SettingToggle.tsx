import type { JSX } from "@solidjs/web";
import { Label, Switch } from "@trieoh/ui-solid";
import { createSignal, createUniqueId, Show } from "solid-js";
import { describeFailure } from "@/features/admin/shell/LoadError";
import LoaderCircle from "~icons/lucide/loader-circle";
import { SettingRow } from "./SettingRow";

/**
 * A setting that applies as soon as it is switched, from anywhere on the row.
 * When saving fails it goes back to what is really saved and says why.
 */
export function SettingToggle(props: {
  icon: JSX.Element;
  title: string;
  /** Follows the switch, so both always say the same thing. */
  description: (checked: boolean) => string;
  /** Shown under the description, outside the clickable area. */
  link?: JSX.Element;
  checked: boolean;
  /** Return a promise to save remotely; a rejection undoes the change. */
  onChange: (checked: boolean) => void | Promise<void>;
}) {
  const id = createUniqueId();
  const [draft, setDraft] = createSignal<boolean>();
  const [failure, setFailure] = createSignal<string>();
  const saving = () => draft() !== undefined;
  const checked = () => draft() ?? props.checked;

  async function change(next: boolean) {
    if (saving()) return;
    setFailure(undefined);
    setDraft(next);
    try {
      await props.onChange(next);
    } catch (error) {
      setFailure(describeFailure(error, props.title).reason);
    } finally {
      setDraft(undefined);
    }
  }

  return (
    <SettingRow
      class="relative transition-colors hover:border-muted-foreground/50"
      icon={
        <Show when={saving()} fallback={props.icon}>
          <LoaderCircle class="size-5 animate-spin" aria-hidden="true" />
        </Show>
      }
      title={
        // Covers the row, so there is no need to aim at the switch.
        <Label
          for={id}
          class={
            "text-[length:inherit] font-semibold after:absolute after:inset-0 after:content-[''] " +
            (saving() ? "after:cursor-wait" : "after:cursor-pointer")
          }
        >
          {props.title}
        </Label>
      }
      description={
        <>
          <p id={`${id}-description`}>{props.description(checked())}</p>
          <Show when={props.link}>
            <div class="relative z-10 mt-2 w-fit empty:hidden">{props.link}</div>
          </Show>
          <p role="status" class={failure() ? "mt-1.5 text-destructive" : ""}>
            <Show when={failure()}>
              {(reason) => `Not saved. ${reason()}`}
            </Show>
          </p>
        </>
      }
    >
      <Switch
        id={id}
        aria-describedby={`${id}-description`}
        checked={checked()}
        disabled={saving()}
        onChange={(next) => void change(next)}
      />
    </SettingRow>
  );
}

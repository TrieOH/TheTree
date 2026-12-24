import type { HotkeyInput } from "./hotkey-definition";
import type { JSX } from "@solidjs/web";
import { For, Show } from "solid-js";
import { createHotkeys } from "./hotkeys";
import { Kbd } from "./kbd";
import { cn } from "./lib/cn";
import { createRovingKeyboard } from "./lib/roving";

export type DropdownMenuItem =
  | {
      id: string;
      label: string;
      icon?: JSX.Element;
      shortcut?: HotkeyInput;
      destructive?: boolean;
      disabled?: boolean;
      onSelect: () => void;
    }
  | { id: string; separator: true; label?: string };

type ActionItem = Exclude<DropdownMenuItem, { separator: true }>;

/** Registers each item's shortcut while `enabled()` holds. */
export function createMenuHotkeys(
  items: () => readonly DropdownMenuItem[],
  enabled: () => boolean,
  run: (item: ActionItem) => void,
) {
  createHotkeys(() =>
    items().flatMap((item) =>
      "separator" in item || !item.shortcut
        ? []
        : [
            {
              hotkey: item.shortcut,
              options: { enabled: !item.disabled && enabled() },
              callback: () => run(item),
            },
          ],
    ),
  );
}

/** Keyboard-navigable menu body shared by DropdownMenu and ContextMenu. */
export function MenuItems(props: {
  items: readonly DropdownMenuItem[];
  close: () => void;
}) {
  const keyboard = createRovingKeyboard('[role="menuitem"]:not([disabled])');
  return (
    <div
      onKeyDown={(event) => {
        if (event.key === "Tab") props.close();
        else keyboard(event);
      }}
    >
      <For each={props.items}>
        {(item) =>
          "separator" in item ? (
            <>
              <div role="separator" class="my-1 border-t border-border" />
              <Show when={item.label}>
                <p class="px-2 py-1 text-xs font-medium text-muted-foreground">
                  {item.label}
                </p>
              </Show>
            </>
          ) : (
            <button
              type="button"
              role="menuitem"
              tabindex={-1}
              data-label={item.label}
              disabled={item.disabled}
              class={cn(
                "flex w-full min-w-0 items-center gap-2 rounded-md px-2 py-2 text-left text-sm outline-none hover:bg-muted focus:bg-muted disabled:pointer-events-none disabled:opacity-40",
                item.destructive && "text-destructive",
              )}
              onClick={() => {
                if (!item.disabled) {
                  props.close();
                  item.onSelect();
                }
              }}
            >
              <Show when={item.icon}>
                <span aria-hidden="true" class="shrink-0 [&>svg]:size-4">
                  {item.icon}
                </span>
              </Show>
              <span class="min-w-0 flex-1 wrap-anywhere">{item.label}</span>
              <Show when={item.shortcut}>
                <Kbd keys={item.shortcut!} />
              </Show>
            </button>
          )
        }
      </For>
    </div>
  );
}

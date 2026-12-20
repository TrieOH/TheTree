import { Portal, type JSX } from "@solidjs/web";
import { Show, createEffect, createSignal } from "solid-js";
import { MenuItems, createMenuHotkeys, type DropdownMenuItem } from "./menu-items";
import { cn } from "./lib/cn";
import { shapeClass, type Shape } from "./lib/shape";

export interface ContextMenuProps {
  items: readonly DropdownMenuItem[];
  /** The region that opens the menu on right-click, Shift+F10 or the Menu key. */
  children: JSX.Element;
  ariaLabel: string;
  disabled?: boolean;
  width?: number;
  shape?: Shape;
  /** Class for the wrapper around `children`. */
  class?: string;
  menuClass?: string;
  onOpenChange?: (open: boolean) => void;
}

/** Right-click menu anchored at the pointer, sharing DropdownMenu's items and keyboard model. */
export function ContextMenu(props: ContextMenuProps) {
  const [point, setPoint] = createSignal<{ x: number; y: number }>();
  const [panel, setPanel] = createSignal<HTMLDivElement>();
  const [position, setPosition] = createSignal({ top: 0, left: 0 });
  let region: HTMLDivElement | undefined;
  let returnFocus: HTMLElement | null = null;

  const open = () => point() !== undefined;
  const show = (x: number, y: number) => {
    returnFocus = document.activeElement as HTMLElement | null;
    setPoint({ x, y });
    props.onOpenChange?.(true);
  };
  const dismiss = () => {
    if (!open()) return;
    setPoint(undefined);
    props.onOpenChange?.(false);
  };
  const close = () => {
    const restore = panel()?.contains(document.activeElement);
    dismiss();
    if (restore) (returnFocus ?? region)?.focus({ preventScroll: true });
  };

  createMenuHotkeys(
    () => props.items,
    () => !props.disabled && open(),
    (item) => {
      close();
      item.onSelect();
    },
  );

  createEffect(
    () => props.disabled,
    (disabled) => {
      if (disabled) dismiss();
    },
  );

  createEffect(
    () => ({ at: point(), panel: panel() }),
    ({ at, panel }) => {
      if (!at || !panel) return;
      if (typeof panel.showPopover === "function" && panel.isConnected)
        panel.showPopover();
      const place = () => {
        const p = panel.getBoundingClientRect();
        // Open down-right of the pointer; flip toward the pointer when it would overflow.
        const left = at.x + p.width + 8 > innerWidth ? at.x - p.width : at.x;
        const top = at.y + p.height + 8 > innerHeight ? at.y - p.height : at.y;
        setPosition({
          left: Math.max(8, Math.min(left, innerWidth - p.width - 8)),
          top: Math.max(8, Math.min(top, innerHeight - p.height - 8)),
        });
      };
      place();
      panel
        .querySelector<HTMLElement>('[role="menuitem"]:not([disabled])')
        ?.focus({ preventScroll: true });

      const outside = (event: PointerEvent) => {
        if (!panel.contains(event.target as Node)) dismiss();
      };
      const focus = (event: FocusEvent) => {
        if (!panel.contains(event.target as Node)) dismiss();
      };
      const keyboard = (event: KeyboardEvent) => {
        if (event.key === "Escape") {
          event.preventDefault();
          event.stopPropagation();
          close();
        }
      };
      document.addEventListener("pointerdown", outside);
      document.addEventListener("focusin", focus);
      panel.addEventListener("keydown", keyboard);
      window.addEventListener("resize", place);
      window.addEventListener("scroll", dismiss, true);
      return () => {
        if (typeof panel.hidePopover === "function") panel.hidePopover();
        document.removeEventListener("pointerdown", outside);
        document.removeEventListener("focusin", focus);
        panel.removeEventListener("keydown", keyboard);
        window.removeEventListener("resize", place);
        window.removeEventListener("scroll", dismiss, true);
      };
    },
  );

  return (
    <>
      <div
        ref={(el) => (region = el)}
        class={props.class}
        onContextMenu={(event) => {
          if (props.disabled) return;
          event.preventDefault();
          show(event.clientX, event.clientY);
        }}
        onKeyDown={(event) => {
          if (props.disabled) return;
          if (event.key === "ContextMenu" || (event.shiftKey && event.key === "F10")) {
            event.preventDefault();
            const rect = (event.target as HTMLElement).getBoundingClientRect();
            show(rect.left + 8, rect.bottom);
          }
        }}
      >
        {props.children}
      </div>
      <Show when={open()}>
        <Portal mount={region?.closest('[role="dialog"]') ?? undefined}>
          <div
            ref={setPanel}
            popover="manual"
            role="menu"
            aria-label={props.ariaLabel}
            tabindex={-1}
            class={cn(
              "fixed z-100 max-w-[calc(100vw-1rem)] overflow-y-auto overscroll-contain rounded-xl border border-border bg-popover p-1 text-popover-foreground shadow-lg outline-none",
              shapeClass(props.shape, "surface"),
              props.menuClass,
            )}
            style={{
              margin: "0",
              inset: "auto",
              width: `${props.width ?? 224}px`,
              "max-height": "calc(100dvh - 1rem)",
              top: `${position().top}px`,
              left: `${position().left}px`,
            }}
          >
            <MenuItems items={props.items} close={close} />
          </div>
        </Portal>
      </Show>
    </>
  );
}

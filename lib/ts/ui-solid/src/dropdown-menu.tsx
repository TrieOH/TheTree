import { createSignal } from "solid-js";
import { Popover, type PopoverProps } from "./popover";
import { MenuItems, createMenuHotkeys, type DropdownMenuItem } from "./menu-items";
import { cn } from "./lib/cn";

export type { DropdownMenuItem } from "./menu-items";
export interface DropdownMenuProps extends Omit<
  PopoverProps,
  "children" | "role"
> {
  items: readonly DropdownMenuItem[];
  /** Shortcuts are active in the open menu by default. Global opts into closed-menu actions. */
  shortcutScope?: "menu" | "global" | "none";
}
export function DropdownMenu(props: DropdownMenuProps) {
  const [internalOpen, setInternalOpen] = createSignal(false);
  const open = () => props.open ?? internalOpen();
  const changeOpen = (value: boolean) => {
    setInternalOpen(value);
    props.onOpenChange?.(value);
  };
  let closeMenu: (() => void) | undefined;
  createMenuHotkeys(
    () => props.items,
    () =>
      !props.disabled &&
      props.shortcutScope !== "none" &&
      (props.shortcutScope === "global" || open()),
    (item) => {
      if (open()) {
        if (closeMenu) closeMenu();
        else changeOpen(false);
      }
      item.onSelect();
    },
  );
  return (
    <Popover
      {...props}
      open={open()}
      onOpenChange={changeOpen}
      role="menu"
      class={cn("p-1", props.class)}
    >
      {(close) => {
        closeMenu = close;
        return <MenuItems items={props.items} close={close} />;
      }}
    </Popover>
  );
}

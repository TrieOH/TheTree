import { Button, DropdownMenu, type DropdownMenuItem } from "@trieoh/ui-solid";
import Ellipsis from "~icons/lucide/ellipsis";

/** What can be done to one item of a list. Stays above a link over the row. */
export function RowMenu(props: {
  /** Names the item, like "Ações de Produção". */
  label: string;
  items: readonly DropdownMenuItem[];
  disabled?: boolean;
}) {
  return (
    <DropdownMenu
      ariaLabel={props.label}
      align="end"
      width={224}
      shortcutScope="none"
      disabled={props.disabled}
      items={props.items}
      trigger={(trigger) => (
        <Button
          {...trigger}
          variant="ghost"
          size="icon"
          aria-label={props.label}
          title="Ações"
          class="relative z-1 text-muted-foreground"
        >
          <Ellipsis class="size-4" aria-hidden="true" />
        </Button>
      )}
    />
  );
}

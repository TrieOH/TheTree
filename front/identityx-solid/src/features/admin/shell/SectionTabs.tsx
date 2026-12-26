import { Tabs, type TabsItem } from "@trieoh/ui-solid";

/** The console's boxed switch between the sections of one page. */
export function SectionTabs<T extends string>(props: {
  ariaLabel: string;
  items: readonly TabsItem<T>[];
  value: T;
  onChange: (id: T) => void;
}) {
  return (
    <Tabs<T>
      variant="segmented"
      size="sm"
      ariaLabel={props.ariaLabel}
      items={props.items}
      value={props.value}
      onChange={props.onChange}
      class="max-w-full max-sm:w-full"
      listClass="max-w-full max-sm:w-full max-sm:[&>button]:grow max-sm:[&>button]:justify-center border border-border bg-card [&>button]:gap-1.5 [&>button]:px-3 [&>button]:py-1.5 [&>button[aria-selected=true]]:bg-accent/15 [&>button[aria-selected=true]]:shadow-none [&_svg]:size-3.5 max-sm:[&>button]:px-2 max-sm:[&_svg]:hidden [&_.font-mono]:ml-0 [&_.font-mono]:rounded [&_.font-mono]:bg-muted [&_.font-mono]:px-1.5 [&_.font-mono]:font-body [&_.font-mono]:text-muted-foreground"
    />
  );
}

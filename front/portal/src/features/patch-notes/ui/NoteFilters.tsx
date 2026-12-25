import { cn } from "@trieoh/ui-solid";
import { For } from "solid-js";
import ChevronIcon from "~icons/lucide/chevron-down";
import { Pills } from "@/shared/ui/pills";
import { NOTES, NOTE_PRODUCTS, NOTE_TYPES, filterNotes, productColor, productName, type NoteAudience, type NoteFilter, type NoteType } from "../model";

/** One row: a product, a kind of change, and who it's for. */
export function NoteFilters(props: { filter: NoteFilter; onChange: (filter: NoteFilter) => void }) {
  /** How many notes there'd be with this choice, the other two kept. */
  const count = (choice: NoteFilter) => filterNotes(NOTES, { ...props.filter, ...choice }).length;
  const products = () => [
    { value: "", label: "All", count: count({ product: undefined }) },
    ...NOTE_PRODUCTS.map((id) => ({ value: id, label: productName(id), color: productColor(id), count: count({ product: id }) })),
  ];
  return (
    <div class="flex flex-wrap items-center gap-x-2 gap-y-1 border-b border-border pb-3">
      <Pills
        label="Product"
        class="-ml-2.5 mr-auto max-w-full"
        items={products()}
        value={props.filter.product ?? ""}
        onChange={(product) => props.onChange({ ...props.filter, product: product || undefined })}
      />
      <Menu
        label="Kind of change"
        value={props.filter.type ?? ""}
        onChange={(type) => props.onChange({ ...props.filter, type: (type || undefined) as NoteType | undefined })}
        options={[
          { value: "", label: "Any change" },
          ...(Object.keys(NOTE_TYPES) as NoteType[]).map((type) => ({ value: type, label: `${NOTE_TYPES[type].label} (${count({ type })})` })),
        ]}
      />
      <Menu
        label="Who it's for"
        value={props.filter.audience ?? ""}
        onChange={(audience) => props.onChange({ ...props.filter, audience: (audience || undefined) as NoteAudience | undefined })}
        options={[
          { value: "", label: "For everyone" },
          { value: "users", label: `For users (${count({ audience: "users" })})` },
          { value: "developers", label: `For developers (${count({ audience: "developers" })})` },
        ]}
      />
    </div>
  );
}

function Menu(props: { label: string; value: string; options: readonly { value: string; label: string }[]; onChange: (value: string) => void }) {
  return (
    <span class={cn("relative rounded-md hover:bg-foreground/[0.07]", props.value ? "text-accent" : "text-muted-foreground")}>
      <select
        aria-label={props.label}
        value={props.value}
        onChange={(event) => props.onChange(event.currentTarget.value)}
        class="cursor-pointer appearance-none rounded-md bg-transparent py-1.5 pl-2.5 pr-7 text-[13.5px] focus-visible:outline-2 focus-visible:outline-ring"
      >
        <For each={props.options}>
          {(option) => (
            <option value={option.value} class="bg-popover text-popover-foreground" selected={option.value === props.value}>
              {option.label}
            </option>
          )}
        </For>
      </select>
      <ChevronIcon class="pointer-events-none absolute right-2 top-1/2 size-3.5 -translate-y-1/2" aria-hidden="true" />
    </span>
  );
}

import { Combobox } from "@trieoh/ui-solid";
import { keyIn, keysOf } from "@/shared/lib/keys-of";

/** Filters a list by one of the values that `names` has, or by none of them. */
export function ChoiceFilter<T extends string>(props: {
  label: string;
  /** What no value at all is called, like "Todos os status". */
  all: string;
  names: Readonly<Partial<Record<T, string>>>;
  value?: T;
  class?: string;
  /** Long lists can also be searched, by the values too. */
  searchable?: boolean;
  onChange: (value?: T) => void;
}) {
  return (
    <Combobox
      class={props.class}
      searchable={props.searchable ?? false}
      aria-label={props.label}
      placeholder={props.all}
      options={[
        { value: "", label: props.all },
        ...keysOf(props.names).map((value) => ({
          value,
          label: props.names[value] ?? value,
          keywords: value,
        })),
      ]}
      value={props.value ?? ""}
      onChange={(chosen) => props.onChange(keyIn(props.names, chosen))}
    />
  );
}

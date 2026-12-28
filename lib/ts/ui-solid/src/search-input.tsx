import { createEffect, createSignal, onCleanup } from "solid-js";
import SearchIcon from "~icons/lucide/search";
import { Input, type InputProps } from "./input";
import { cn } from "./lib/cn";

export interface SearchInputProps {
  ref?: InputProps["ref"];
  shape?: InputProps["shape"];
  disabled?: boolean;
  required?: boolean;
  readonly?: boolean;
  id?: string;
  name?: string;
  value: string;
  onInput: NonNullable<InputProps["onInput"]>;
  placeholder?: string;
  "aria-label": string;
  class?: string;
}

export function SearchInput(props: SearchInputProps) {
  return (
    <div class={cn("relative w-full", props.class)}>
      <SearchIcon
        class="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground"
        aria-hidden="true"
      />
      <Input
        ref={props.ref}
        type="search"
        shape={props.shape}
        disabled={props.disabled}
        required={props.required}
        readonly={props.readonly}
        id={props.id}
        name={props.name}
        value={props.value}
        onInput={props.onInput}
        placeholder={props.placeholder}
        aria-label={props["aria-label"]}
        class="pl-9"
      />
    </div>
  );
}

export interface DebouncedSearchInputProps extends Omit<
  SearchInputProps,
  "onInput"
> {
  /** Delay in milliseconds. Defaults to 300. Use 0 for immediate search. */
  delayMs?: number;
  onValueChange: (value: string) => void;
}

/** Displays keystrokes immediately and publishes the settled term to its caller. */
export function DebouncedSearchInput(props: DebouncedSearchInputProps) {
  const [draft, setDraft] = createSignal<{
    value: string;
    base: string | undefined;
  }>();
  let timer: ReturnType<typeof setTimeout> | undefined;
  onCleanup(() => clearTimeout(timer));

  createEffect(
    () => props.value,
    () => {
      clearTimeout(timer);
      setDraft(undefined);
    },
  );

  const value = () => {
    const pending = draft();
    return pending && pending.base === props.value
      ? pending.value
      : props.value;
  };

  return (
    <SearchInput
      {...props}
      value={value()}
      onInput={(event) => {
        clearTimeout(timer);
        const value = event.currentTarget.value;
        const base = props.value;
        setDraft({ value, base });
        const delay = props.delayMs ?? 300;
        if (delay <= 0 || !value.trim()) {
          props.onValueChange(value);
        } else if (value !== base) {
          timer = setTimeout(() => {
            if (props.value === base) props.onValueChange(value);
          }, delay);
        }
      }}
    />
  );
}

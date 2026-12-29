import type { JSX } from "@solidjs/web";
import { Combobox, cn } from "@trieoh/ui-solid";
import { For, Match, Show, Switch } from "solid-js";
import CalendarClock from "~icons/lucide/calendar-clock";
import CalendarIcon from "~icons/lucide/calendar";
import CheckSquare from "~icons/lucide/square-check";
import Clock from "~icons/lucide/clock";
import Hash from "~icons/lucide/hash";
import Link from "~icons/lucide/link";
import List from "~icons/lucide/list";
import Mail from "~icons/lucide/mail";
import Paperclip from "~icons/lucide/paperclip";
import Phone from "~icons/lucide/phone";
import Type from "~icons/lucide/type";
import type { OptionI } from "@/features/fields/model";
import type { FieldAnswerableI } from "@/features/submissions/model";
import { formatPhoneMask } from "@/shared/lib/helpers/mask";

export interface FieldRendererProps {
  field: FieldAnswerableI;
  value: unknown;
  error?: string;
  onChange: (fieldId: string, value: unknown) => void;
}

const inputClass =
  "h-10 w-full rounded-md border bg-card px-4 text-sm text-foreground outline-none transition-all placeholder:text-muted-foreground/50 focus:border-primary focus:ring-2 focus:ring-primary/5 focus:shadow-sm";

const inputStateClass = (error?: string) =>
  error
    ? "border-destructive bg-destructive/5"
    : "border-border group-hover:border-border/80";

const choiceClass = (selected: boolean) =>
  cn(
    "flex h-10 w-full cursor-pointer items-center gap-3 rounded-md border px-4 transition-all",
    selected
      ? "border-primary bg-primary/5 shadow-xs"
      : "border-border bg-card/50 hover:border-border/80 hover:bg-card hover:shadow-xs",
  );

function getPlaceholder(field: FieldAnswerableI): string {
  const p: unknown = field.field.placeholder;
  if (typeof p === "object" && p !== null && "value" in p)
    return (p as { value: string }).value;
  return typeof p === "string" ? p : "";
}

function getInputType(fieldType: string): string {
  switch (fieldType) {
    case "email":
      return "email";
    case "phone":
      return "tel";
    case "url":
      return "url";
    case "date":
      return "date";
    case "time":
      return "time";
    case "datetime":
      return "datetime-local";
    case "int":
    case "float":
      return "number";
    default:
      return "text";
  }
}

function getStep(fieldType: string): string | undefined {
  if (fieldType === "int") return "1";
  if (fieldType === "float") return "0.01";
  return undefined;
}

function FieldIcon(props: { type: string }): JSX.Element {
  return (
    <Switch fallback={<Type class="size-3.5" />}>
      <Match when={props.type === "email"}>
        <Mail class="size-3.5" />
      </Match>
      <Match when={props.type === "phone"}>
        <Phone class="size-3.5" />
      </Match>
      <Match when={props.type === "url"}>
        <Link class="size-3.5" />
      </Match>
      <Match when={props.type === "date"}>
        <CalendarIcon class="size-3.5" />
      </Match>
      <Match when={props.type === "time"}>
        <Clock class="size-3.5" />
      </Match>
      <Match when={props.type === "datetime"}>
        <CalendarClock class="size-3.5" />
      </Match>
      <Match when={props.type === "int" || props.type === "float"}>
        <Hash class="size-3.5" />
      </Match>
      <Match when={props.type === "select"}>
        <List class="size-3.5" />
      </Match>
      <Match when={props.type === "file"}>
        <Paperclip class="size-3.5" />
      </Match>
      <Match when={props.type === "bool"}>
        <CheckSquare class="size-3.5" />
      </Match>
    </Switch>
  );
}

export function FieldRenderer(props: FieldRendererProps) {
  const fieldId = () => props.field.field.id;
  const fieldType = () => props.field.field.type;
  const placeholder = () => getPlaceholder(props.field);
  const currentValue = () => (props.value !== undefined ? props.value : "");

  return (
    <div class="mb-5">
      <Show when={fieldType() !== "bool"}>
        <span class="mb-1.5 flex items-center gap-2 text-sm font-medium text-foreground">
          <span class="text-primary/70">
            <FieldIcon type={fieldType()} />
          </span>
          {props.field.field.title}
          <Show when={props.field.field.required}>
            <span class="text-destructive"> *</span>
          </Show>
        </span>
      </Show>

      <Switch
        fallback={
          <TextInput
            field={props.field}
            value={currentValue()}
            error={props.error}
            placeholder={placeholder()}
            onChange={props.onChange}
          />
        }
      >
        <Match when={fieldType() === "select"}>
          <SelectInput
            field={props.field}
            value={currentValue()}
            error={props.error}
            placeholder={placeholder()}
            onChange={(value) => props.onChange(fieldId(), value)}
          />
        </Match>
        <Match when={fieldType() === "bool"}>
          <BoolInput
            field={props.field}
            value={currentValue()}
            onChange={(value) => props.onChange(fieldId(), value)}
          />
        </Match>
        <Match when={fieldType() === "file"}>
          <FileInput
            value={currentValue()}
            error={props.error}
            placeholder={placeholder()}
            onChange={(value) => props.onChange(fieldId(), value)}
          />
        </Match>
      </Switch>

      <Show when={props.field.field.description && !props.error}>
        <p class="mt-1 text-xs text-muted-foreground/80">
          {props.field.field.description}
        </p>
      </Show>
      <Show when={props.error}>
        <p class="mt-1 text-xs text-destructive font-medium">{props.error}</p>
      </Show>
    </div>
  );
}

function SelectInput(props: {
  field: FieldAnswerableI;
  value: unknown;
  error?: string;
  placeholder: string;
  onChange: (value: string[]) => void;
}) {
  const config = () => props.field.field_select_config;
  const behaviour = () => config()?.behaviour ?? "dropdown-radio";
  const isMultiple = () =>
    behaviour() === "checkbox" || behaviour() === "dropdown-checkbox";

  // Options may be plain strings; normalize them to { label, value }.
  const options = (): OptionI[] =>
    ((config()?.options ?? []) as (OptionI | string)[]).map((opt) =>
      typeof opt === "string" ? { label: opt, value: opt } : opt,
    );

  const selectedValues = (): string[] => {
    const value = props.value;
    if (Array.isArray(value)) return value as string[];
    return value ? [String(value)] : [];
  };

  const toggle = (optValue: string, checked: boolean) => {
    if (!isMultiple()) {
      props.onChange([optValue]);
    } else if (checked) {
      props.onChange([...selectedValues(), optValue]);
    } else {
      props.onChange(selectedValues().filter((v) => v !== optValue));
    }
  };

  return (
    <Show
      when={behaviour() === "radio" || isMultiple()}
      fallback={
        // Single-choice dropdown. Multiple choices use the accessible list below.
        <Combobox
          searchable={false}
          value={selectedValues()[0] ?? ""}
          placeholder={props.placeholder || "Select..."}
          options={[
            { value: "", label: props.placeholder || "Select..." },
            ...options(),
          ]}
          triggerClass={cn(
            "h-10 bg-card",
            props.error
              ? "border-destructive bg-destructive/5"
              : "border-border",
          )}
          onChange={(value) => props.onChange(value ? [value] : [])}
        />
      }
    >
      <div class="flex flex-col gap-2 w-full">
        <For each={options()}>
          {(opt) => (
            <label class={choiceClass(selectedValues().includes(opt.value))}>
              <input
                type={isMultiple() ? "checkbox" : "radio"}
                name={props.field.field.id}
                value={opt.value}
                checked={selectedValues().includes(opt.value)}
                onChange={(e) => toggle(opt.value, e.currentTarget.checked)}
                class="h-4 w-4 accent-primary"
              />
              <span class="text-sm text-foreground">{opt.label}</span>
            </label>
          )}
        </For>
      </div>
    </Show>
  );
}

function BoolInput(props: {
  field: FieldAnswerableI;
  value: unknown;
  onChange: (value: boolean) => void;
}) {
  const checked = () => props.value === true || props.value === "true";
  return (
    <label class={choiceClass(checked())}>
      <input
        type="checkbox"
        checked={checked()}
        onChange={(e) => props.onChange(e.currentTarget.checked)}
        class="h-4 w-4 accent-primary"
      />
      <span class="text-sm text-foreground">
        {props.field.field.title}
        <Show when={props.field.field.required}>
          <span class="text-destructive"> *</span>
        </Show>
      </span>
    </label>
  );
}

function FileInput(props: {
  value: unknown;
  error?: string;
  placeholder: string;
  onChange: (value: File) => void;
}) {
  return (
    <div class="w-full">
      <label
        class={cn(
          "flex h-20 w-full cursor-pointer flex-col items-center justify-center rounded-lg border-2 border-dashed transition-all",
          props.error
            ? "border-destructive/30 bg-destructive/5"
            : "border-border bg-card hover:border-primary hover:bg-primary/5 hover:shadow-sm",
        )}
      >
        <div class="flex items-center gap-2">
          <Paperclip class="size-4 text-muted-foreground" />
          <span class="text-xs text-muted-foreground text-center line-clamp-1 px-4">
            {props.value instanceof File
              ? props.value.name
              : props.placeholder || "Click to upload or drag a file here"}
          </span>
        </div>
        <input
          type="file"
          class="hidden"
          onChange={(e) => {
            const file = e.currentTarget.files?.[0];
            if (file) props.onChange(file);
          }}
        />
      </label>
    </div>
  );
}

function TextInput(props: FieldRendererProps & { placeholder: string }) {
  const fieldId = () => props.field.field.id;
  const fieldType = () => props.field.field.type;
  const inputType = () => getInputType(fieldType());

  // https:// is shown as a fixed prefix; the stored value carries it.
  const urlValue = () => {
    const raw = props.value ? String(props.value) : "";
    return raw.startsWith("https://") ? raw.slice(8) : raw;
  };

  // Normalize date values for the native date/datetime inputs.
  const standardValue = () => {
    let inputValue = String(props.value);
    if (!inputValue || inputValue === "null" || inputValue === "undefined")
      return "";
    if (inputType() === "date" && inputValue.includes("T")) {
      inputValue = inputValue.split("T")[0];
    } else if (inputType() === "datetime-local") {
      const date = new Date(inputValue);
      if (!Number.isNaN(date.getTime()))
        inputValue = date.toISOString().slice(0, 16);
    }
    return inputValue;
  };

  return (
    <Switch
      fallback={
        <div class="relative group w-full">
          <input
            type={inputType()}
            step={getStep(fieldType())}
            value={standardValue()}
            placeholder={props.placeholder}
            onInput={(e) => props.onChange(fieldId(), e.currentTarget.value)}
            class={cn(inputClass, inputStateClass(props.error))}
          />
        </div>
      }
    >
      {/* Phone: masked as (dd) dddd-dddd / (dd) ddddd-dddd while typing. */}
      <Match when={fieldType() === "phone"}>
        <div class="relative group w-full">
          <input
            type="tel"
            placeholder={props.placeholder || "(dd) dddd-dddd"}
            value={props.value ? formatPhoneMask(String(props.value)) : ""}
            onInput={(e) => {
              const formatted = formatPhoneMask(e.currentTarget.value);
              // Write the mask back even when the stored value doesn't change
              // (e.g. a typed letter), so the rejected keystroke disappears.
              e.currentTarget.value = formatted;
              props.onChange(fieldId(), formatted);
            }}
            class={cn(inputClass, inputStateClass(props.error))}
          />
        </div>
      </Match>

      {/* URL: https:// prefix badge. */}
      <Match when={fieldType() === "url"}>
        <div
          class={cn(
            "flex w-full rounded-md border has-focus-within:border-primary has-focus-within:ring-2 has-focus-within:ring-primary/5 transition-all group hover:border-border/80",
            props.error ? "border-destructive" : "border-border",
          )}
        >
          <span class="inline-flex items-center px-3 text-xs font-medium text-muted-foreground bg-muted/50 border-r border-border rounded-l-md select-none whitespace-nowrap">
            https://
          </span>
          <input
            type="text"
            placeholder="example.com"
            value={urlValue()}
            onInput={(e) => {
              const clean = e.currentTarget.value.replace(/^https?:\/\//i, "");
              e.currentTarget.value = clean;
              props.onChange(fieldId(), clean ? `https://${clean}` : "");
            }}
            class="h-10 w-full min-w-0 bg-card px-3 text-sm text-foreground outline-none rounded-r-md"
          />
        </div>
      </Match>
    </Switch>
  );
}

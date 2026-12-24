/**
 * FormModal: a config-driven form in a modal (port of the React widget).
 *
 *   <FormModal<NamespaceCreateI>
 *     isOpen={open()}                 // reset to `defaultValues` each time it opens
 *     onClose={() => setOpen(false)}
 *     onSubmit={(data) => create(data)} // called with the schema's decoded output
 *     title="New Namespace"
 *     description="..."
 *     buttonTitle="Create"
 *     formId="create-namespace-form"
 *     schema={namespaceCreateSchema}   // anything with `safeParse` (createSchema from front-core-solid)
 *     fields={NAMESPACE_FIELDS}        // FieldDefinition<T>[] from @/shared/model/form-types
 *     defaultValues={{ name: "" }}
 *     disabled={saving()}              // disables inputs and the submit button
 *   >
 *     {optional extra content, rendered under the fields}
 *   </FormModal>
 *
 * Field `name`s may be dot paths ("select_config.behaviour"); values are stored
 * nested, like react-hook-form did. Field types: text, number, textarea,
 * select (Combobox, "true"/"false" options become booleans), boolean (switch
 * card). `dependsOn` hides a field until another field has one of the given
 * values. A field named `default_value` renders by the current `type` value
 * (select options, date/time pickers, phone mask, https:// URL).
 *
 * Validation runs on submit and then on every change; errors are keyed by the
 * full dot path. Children can read and write the form with `useFormModal()`
 * (the replacement for react-hook-form's useFormContext/useWatch/setValue).
 */
import type { JSX } from "@solidjs/web";
import { Button, Combobox, Input, Label, Switch as Toggle, Textarea, cn } from "@trieoh/ui-solid";
import {
  createContext,
  createEffect,
  createMemo,
  createSignal,
  For,
  Match,
  Show,
  Switch,
  untrack,
  useContext,
  type Accessor,
} from "solid-js";
import CircleAlert from "~icons/lucide/circle-alert";
import { formatPhoneMask, isValidPhone, isValidUrl } from "@/shared/lib/helpers/mask";
import type { FieldDefinition } from "@/shared/model/form-types";
import { Modal } from "./modal";

type Values = Record<string, unknown>;

/** What FormModal needs from a schema: `createSchema(...)` results fit. */
export interface FormModalSchema<T> {
  safeParse(input: unknown):
    | { readonly success: true; readonly data: T }
    | {
        readonly success: false;
        readonly error: {
          readonly issues: ReadonlyArray<{
            readonly message: string;
            readonly path?: ReadonlyArray<PropertyKey>;
          }>;
        };
      };
}

export interface FormModalProps<T> {
  isOpen: boolean;
  onSubmit: (data: T) => void;
  onClose: () => void;
  title: string;
  description: string;
  buttonTitle: string;
  formId: string;
  defaultValues?: Partial<T> | Values;
  fields: FieldDefinition<T>[];
  schema: FormModalSchema<T>;
  disabled?: boolean;
  children?: JSX.Element;
  /**
   * Runs after each user edit, inside the input's event handler: the place to
   * derive one field from another (e.g. a key from a title) without an effect
   * that reads and writes the same values.
   */
  onFieldChange?: (path: string, value: unknown, form: FormModalContextValue) => void;
}

/** Back-compat name of the React props interface. */
export type PropsI<T> = FormModalProps<T>;

export interface FormModalContextValue {
  /** All current values (nested objects for dot paths). */
  values: Accessor<Values>;
  getValue: (path: string) => unknown;
  /** Sets a value. Programmatic writes don't mark the field dirty. */
  setValue: (path: string, value: unknown, options?: { dirty?: boolean }) => void;
  /** Whether the user has edited this field since the modal opened. */
  isDirty: (path: string) => boolean;
  errors: Accessor<Record<string, string>>;
}

const FormModalContext = createContext<FormModalContextValue>();

/** Access the surrounding FormModal from its children. */
export function useFormModal(): FormModalContextValue {
  const context = useContext(FormModalContext);
  if (!context) throw new Error("useFormModal must be used inside <FormModal>");
  return context;
}

function getPath(values: Values, path: string): unknown {
  return path.split(".").reduce<unknown>((acc, key) => {
    if (acc && typeof acc === "object" && key in acc) {
      return (acc as Values)[key];
    }
    return undefined;
  }, values);
}

function setPath(values: Values, path: string, value: unknown): Values {
  const [head, ...rest] = path.split(".");
  if (rest.length === 0) return { ...values, [head]: value };
  const child = values[head];
  return {
    ...values,
    [head]: setPath(
      child && typeof child === "object" ? (child as Values) : {},
      rest.join("."),
      value,
    ),
  };
}

function cloneValues(values: unknown): Values {
  return values && typeof values === "object"
    ? (structuredClone(values) as Values)
    : {};
}

const fieldClass = (error: unknown) => cn("rounded-md border-border", error ? "border-destructive" : undefined);

export function FormModal<T>(props: FormModalProps<T>) {
  const [values, setValues] = createSignal<Values>({});
  const [errors, setErrors] = createSignal<Record<string, string>>({});
  const [dirty, setDirty] = createSignal<Record<string, true>>({});
  const [submitted, setSubmitted] = createSignal(false);
  // Signal reads lag writes until the next flush; this mirror is always current,
  // so back-to-back setValue calls (a child deriving one field from another)
  // don't overwrite each other.
  let latest: Values = {};

  const validate = (current: Values): T | undefined => {
    const result = props.schema.safeParse(current);
    if (result.success) {
      setErrors({});
      return result.data;
    }
    const next: Record<string, string> = {};
    for (const issue of result.error.issues) {
      const key = (issue.path ?? []).map(String).join(".");
      // Effect reports an absent key as "Missing key"; say what the user can act on.
      const message = /^missing key$/i.test(issue.message) ? "This field is required" : issue.message;
      if (key && !next[key]) next[key] = message;
    }
    setErrors(next);
    return undefined;
  };

  // Reset whenever the modal opens (or its defaults change while open).
  createEffect(
    () => [props.isOpen, props.defaultValues] as const,
    ([isOpen, defaults]) => {
      if (!isOpen) return;
      latest = cloneValues(defaults);
      // Text inputs start empty, not absent, so the schema reports its own
      // message (e.g. "at least 3 characters") like react-hook-form did.
      for (const field of untrack(() => props.fields)) {
        const path = String(field.name);
        // Only always-visible top-level fields: seeding a conditional or nested
        // one (e.g. select_config.options) would create objects the schema then validates.
        if (
          (field.type === "text" || field.type === "textarea") &&
          !field.dependsOn &&
          !path.includes(".") &&
          getPath(latest, path) === undefined
        )
          latest = setPath(latest, path, "");
      }
      setValues(latest);
      setErrors({});
      setDirty({});
      setSubmitted(false);
    },
  );

  const setValue = (path: string, value: unknown, options?: { dirty?: boolean }) => {
    latest = setPath(latest, path, value);
    setValues(latest);
    if (options?.dirty) setDirty((current) => ({ ...current, [path]: true }));
    // After the first submit, keep errors in sync while the user fixes them.
    // untrack: setValue is also called from children's effects.
    if (untrack(submitted)) validate(latest);
  };

  // User input: marks the field dirty.
  const change = (path: string, value: unknown) => {
    setValue(path, value, { dirty: true });
    props.onFieldChange?.(path, value, context);
  };

  const context: FormModalContextValue = {
    values,
    getValue: (path) => getPath(values(), path),
    setValue,
    isDirty: (path) => dirty()[path] === true,
    errors,
  };

  const isVisible = (field: FieldDefinition<T>) => {
    if (!field.dependsOn) return true;
    const depValue = getPath(values(), String(field.dependsOn.field));
    const accepted = Array.isArray(field.dependsOn.value)
      ? field.dependsOn.value
      : [field.dependsOn.value];
    return accepted.some((v) => depValue === v || String(depValue) === String(v));
  };

  const visibleFields = createMemo(() => props.fields.filter(isVisible));

  const handleSubmit = (event: SubmitEvent) => {
    event.preventDefault();
    setSubmitted(true);
    const current = latest;
    const data = validate(current);
    if (data === undefined) return;

    // Validate default_value against the selected field type.
    const currentType = current.type as string | undefined;
    const defaultValue = current.default_value as string | undefined;
    if (defaultValue && defaultValue !== "__none__") {
      if (currentType === "phone" && !isValidPhone(defaultValue)) {
        setErrors({ default_value: "Invalid phone number — must have at least 10 digits" });
        return;
      }
      if (currentType === "url" && !isValidUrl(defaultValue)) {
        setErrors({ default_value: "Invalid URL" });
        return;
      }
    }

    props.onSubmit(data);
  };

  return (
    <Modal
      isOpen={props.isOpen}
      onClose={props.onClose}
      title={props.title}
      description={props.description}
    >
      <FormModalContext value={context}>
        <form id={props.formId} novalidate onSubmit={handleSubmit} class="space-y-6">
          <For each={visibleFields()}>
            {(field) => {
              const name = () => String(field.name);
              const error = () => errors()[name()];
              const inputId = () => `${props.formId}-${name().replaceAll(".", "-")}`;

              return (
                <div class="space-y-2">
                  <Show when={field.type !== "boolean"}>
                    <Label for={inputId()} class="text-xs font-semibold text-muted-foreground">
                      {field.label}
                      <Show
                        when={field.required === false}
                        fallback={<span class="ml-1 text-destructive">*</span>}
                      >
                        <span class="ml-1.5 font-normal text-muted-foreground/60">(optional)</span>
                      </Show>
                    </Label>
                  </Show>
                  <FieldInput
                    field={field}
                    id={inputId()}
                    value={getPath(values(), name())}
                    values={values()}
                    error={error()}
                    disabled={props.disabled}
                    onChange={(value) => change(name(), value)}
                  />
                  <Show when={error()}>
                    <span class="text-[10px] font-bold text-destructive uppercase tracking-widest flex items-start gap-1">
                      <CircleAlert class="w-3 h-3 shrink-0" />
                      <span class="-mt-px">{error()}</span>
                    </span>
                  </Show>
                </div>
              );
            }}
          </For>
          {props.children}
          <div class="flex justify-end pt-2">
            <Button
              type="submit"
              disabled={props.disabled}
              class="w-full rounded-sm font-bold transition-all h-10"
            >
              {props.buttonTitle}
            </Button>
          </div>
        </form>
      </FormModalContext>
    </Modal>
  );
}

export default FormModal;

interface FieldInputProps<T> {
  field: FieldDefinition<T>;
  id: string;
  value: unknown;
  values: Values;
  error?: string;
  disabled?: boolean;
  onChange: (value: unknown) => void;
}

const asText = (value: unknown) => (value === undefined || value === null ? "" : String(value));

function FieldInput<T>(props: FieldInputProps<T>) {
  const isDefaultValue = () => String(props.field.name) === "default_value";
  const currentType = () => props.values.type;
  const disabled = () => props.field.disabled || props.disabled;

  return (
    <Switch
      fallback={
        <Input
          id={props.id}
          type={props.field.type === "number" ? "number" : "text"}
          placeholder={props.field.placeholder}
          min={props.field.min}
          max={props.field.max}
          disabled={disabled()}
          aria-invalid={!!props.error}
          class={fieldClass(props.error)}
          value={asText(props.value)}
          onInput={(event) => {
            const raw = event.currentTarget.value;
            if (props.field.type === "number") {
              props.onChange(raw === "" ? undefined : Number(raw));
            } else {
              props.onChange(raw);
            }
          }}
        />
      }
    >
      <Match when={props.field.type === "boolean"}>
        <BooleanCard
          id={props.id}
          label={props.field.label}
          hint={props.field.placeholder}
          checked={props.value === true}
          disabled={disabled()}
          onChange={props.onChange}
        />
      </Match>

      <Match when={props.field.type === "select"}>
        <Combobox
          id={props.id}
          searchable={false}
          placeholder={props.field.placeholder ?? "Select…"}
          disabled={disabled()}
          triggerClass={cn("rounded-sm border-border w-full", props.error && "border-destructive")}
          options={(props.field.options ?? []).map((opt) => ({
            value: String(opt.value),
            label: opt.label,
          }))}
          value={asText(props.value)}
          onChange={(value) =>
            props.onChange(value === "true" ? true : value === "false" ? false : value)
          }
        />
      </Match>

      <Match when={props.field.type === "textarea"}>
        <Textarea
          id={props.id}
          placeholder={props.field.placeholder}
          rows={props.field.rows ?? 3}
          disabled={disabled()}
          aria-invalid={!!props.error}
          class={cn("rounded-md border-border min-h-20", props.error && "border-destructive")}
          value={asText(props.value)}
          onInput={(event) => props.onChange(event.currentTarget.value)}
        />
      </Match>

      {/* default_value renders differently depending on the selected field type */}
      <Match when={isDefaultValue() && currentType() === "select"}>
        <Combobox
          id={props.id}
          searchable={false}
          placeholder="Select a default value…"
          disabled={disabled()}
          triggerClass={cn("rounded-sm border-border w-full", props.error && "border-destructive")}
          options={[
            { value: "__none__", label: "None" },
            ...asText(getPath(props.values, "select_config.options"))
              .split("\n")
              .map((s) => s.trim())
              .filter(Boolean)
              .map((opt) => ({ value: opt, label: opt })),
          ]}
          value={props.value === undefined || props.value === null ? "__none__" : asText(props.value)}
          onChange={(value) => props.onChange(value === "__none__" ? undefined : value)}
        />
      </Match>

      <Match
        when={
          isDefaultValue() &&
          (currentType() === "date" || currentType() === "time" || currentType() === "datetime")
        }
      >
        <Input
          id={props.id}
          type={
            currentType() === "date" ? "date" : currentType() === "time" ? "time" : "datetime-local"
          }
          disabled={disabled()}
          aria-invalid={!!props.error}
          class={fieldClass(props.error)}
          value={asText(props.value)}
          onInput={(event) => props.onChange(event.currentTarget.value || undefined)}
        />
      </Match>

      <Match when={isDefaultValue() && currentType() === "phone"}>
        <Input
          id={props.id}
          type="text"
          inputmode="tel"
          placeholder="(dd) dddd-dddd"
          disabled={disabled()}
          aria-invalid={!!props.error}
          class={fieldClass(props.error)}
          value={asText(props.value)}
          onInput={(event) => {
            const masked = formatPhoneMask(event.currentTarget.value);
            // Keep the DOM in step even when the mask leaves the value unchanged.
            event.currentTarget.value = masked;
            props.onChange(masked);
          }}
        />
      </Match>

      <Match when={isDefaultValue() && currentType() === "url"}>
        <div class="flex rounded-md border-border border has-focus-within:border-ring has-focus-within:ring-3 has-focus-within:ring-ring/50 transition-[color,box-shadow]">
          <span class="inline-flex items-center px-2.5 text-xs font-medium text-muted-foreground bg-muted/50 border-r border-border rounded-l-md select-none whitespace-nowrap">
            https://
          </span>
          <input
            id={props.id}
            type="text"
            placeholder="example.com"
            disabled={disabled()}
            value={asText(props.value).replace(/^https:\/\//, "")}
            onInput={(event) => {
              // Strip any https:// the user typed/pasted so we don't double up.
              const clean = event.currentTarget.value.replace(/^https?:\/\//i, "");
              props.onChange(clean ? `https://${clean}` : "");
            }}
            class="h-9 w-full min-w-0 bg-transparent px-2.5 py-1 text-base outline-none md:text-sm"
          />
        </div>
      </Match>
    </Switch>
  );
}

function BooleanCard(props: {
  id: string;
  label: string;
  hint?: string;
  checked: boolean;
  disabled?: boolean;
  onChange: (checked: boolean) => void;
}) {
  return (
    <label
      for={props.id}
      class={cn(
        "flex items-center justify-between rounded-md border p-3.5 transition-all cursor-pointer group select-none",
        props.checked
          ? "border-primary/40 bg-primary/5 shadow-xs"
          : "border-border bg-card/50 hover:border-border/80 hover:bg-muted/10",
      )}
    >
      <div class="space-y-1 pr-4">
        <div class="text-sm font-medium tracking-tight text-foreground">{props.label}</div>
        <Show when={props.hint}>
          <div class="text-[11px] leading-relaxed text-muted-foreground/80 font-medium">
            {props.hint}
          </div>
        </Show>
      </div>
      <Toggle
        id={props.id}
        checked={props.checked}
        disabled={props.disabled}
        onChange={props.onChange}
      />
    </label>
  );
}

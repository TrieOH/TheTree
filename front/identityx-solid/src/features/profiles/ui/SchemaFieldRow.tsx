import { Button, cn, InputLabel } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import Trash2 from "~icons/lucide/trash-2";
import { accessInput, AccessSelect } from "@/features/admin/shell/AccessFields";
import {
  FIELD_TYPE_OPTIONS,
  sanitizeFieldKey,
  type SchemaField,
  type SchemaFieldType,
} from "../model/schema-builder";

export function SchemaFieldRow(props: {
  field: SchemaField;
  disabled?: boolean;
  onChange: (patch: Partial<SchemaField>) => void;
  onRemove: () => void;
}) {
  return (
    <div class="rounded-xl border border-border bg-background/40 p-3.5 transition-colors hover:border-foreground/15">
      <div class="mb-3 flex items-center justify-between gap-2 border-b border-border/60 pb-2.5">
        <span class="truncate font-mono text-xs font-medium text-muted-foreground">
          {props.field.key || "new_field"}
        </span>
        <div class="flex items-center gap-2">
          <button
            type="button"
            role="switch"
            aria-checked={props.field.required ? "true" : "false"}
            disabled={props.disabled}
            onClick={() => props.onChange({ required: !props.field.required })}
            class="inline-flex items-center gap-2 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground disabled:opacity-50"
          >
            <span
              class={cn(
                "relative inline-flex h-4.5 w-8 shrink-0 items-center rounded-full border transition-colors",
                props.field.required
                  ? "border-accent/40 bg-accent"
                  : "border-border bg-muted",
              )}
            >
              <span
                class={cn(
                  "inline-block size-3 rounded-full bg-white shadow-xs transition-transform",
                  props.field.required ? "translate-x-3.5" : "translate-x-0.5",
                )}
              />
            </span>
            <span>Required</span>
          </button>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            aria-label={`Remove ${props.field.title || props.field.key || "field"}`}
            class="size-8 p-0 text-destructive hover:text-destructive"
            disabled={props.disabled}
            onClick={props.onRemove}
          >
            <Trash2 class="size-3.5" aria-hidden="true" />
          </Button>
        </div>
      </div>

      <div class="grid gap-3 sm:grid-cols-3">
        <InputLabel
          {...accessInput}
          name={`title_${props.field.id}`}
          label="Label"
          placeholder="Display name"
          disabled={props.disabled}
          value={props.field.title}
          onInput={(e) => {
            const title = e.currentTarget.value;
            const patch: Partial<SchemaField> = { title };
            if (!props.field.key) patch.key = sanitizeFieldKey(title);
            props.onChange(patch);
          }}
        />
        <InputLabel
          {...accessInput}
          name={`key_${props.field.id}`}
          label="Field key"
          placeholder="display_name"
          disabled={props.disabled}
          value={props.field.key}
          onInput={(e) =>
            props.onChange({
              key: e.currentTarget.value.replace(/[^a-zA-Z0-9_-]/g, ""),
            })
          }
        />
        <AccessSelect
          caption="Type"
          placeholder="Type"
          aria-label="Field type"
          searchable={false}
          value={props.field.type}
          options={FIELD_TYPE_OPTIONS.filter(
            (item) => item.value !== "other" || props.field.type === "other",
          ).map((item) => ({ value: item.value, label: item.label }))}
          onChange={(value) => {
            if (
              value === "string" ||
              value === "number" ||
              value === "boolean" ||
              value === "enum"
            ) {
              props.onChange({ type: value as SchemaFieldType });
            }
          }}
        />
      </div>

      <div
        class={cn(
          "mt-3 grid gap-3",
          props.field.type === "enum" && "sm:grid-cols-2",
        )}
      >
        <InputLabel
          {...accessInput}
          name={`desc_${props.field.id}`}
          label="Description (optional)"
          placeholder="Short helper text shown to users"
          disabled={props.disabled}
          value={props.field.description}
          onInput={(e) => props.onChange({ description: e.currentTarget.value })}
        />
        <Show when={props.field.type === "enum"}>
          <InputLabel
            {...accessInput}
            name={`opts_${props.field.id}`}
            label="Options (comma-separated)"
            placeholder="admin, member, guest"
            disabled={props.disabled}
            value={props.field.options}
            onInput={(e) => props.onChange({ options: e.currentTarget.value })}
          />
        </Show>
      </div>
    </div>
  );
}

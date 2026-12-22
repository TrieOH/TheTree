import { cn } from "@trieoh/ui-solid";
import { For } from "solid-js";
import type { OptionI } from "@/features/fields/model";
import type { FieldAnswerableI, StepAnswerableI } from "@/features/submissions/model";

export interface ReviewStepProps {
  steps: StepAnswerableI[];
  fields: Record<string, FieldAnswerableI[]>;
  formData: Record<string, unknown>;
}

function selectOptions(field: FieldAnswerableI): OptionI[] {
  const raw = (field.field_select_config?.options ?? field.field.config?.options ?? []) as (
    | OptionI
    | string
  )[];
  return raw.map((opt) => (typeof opt === "string" ? { label: opt, value: opt } : opt));
}

function formatValue(field: FieldAnswerableI, value: unknown): string {
  if (value === undefined || value === "" || value === null) return "-";

  if (field.field.type === "bool") {
    return value === true || value === "true" ? "Yes" : "No";
  }

  if (field.field.type === "select") {
    const options = selectOptions(field);
    const label = (v: unknown) => options.find((o) => o.value === v)?.label ?? String(v);
    return Array.isArray(value) ? value.map(label).join(", ") : label(value);
  }

  if (field.field.type === "file") {
    return (value as File).name;
  }

  return String(value);
}

export function ReviewStep(props: ReviewStepProps) {
  // Only review steps that have fields.
  const reviewSteps = () => props.steps.filter((s) => props.fields[s.step.id].length > 0);

  return (
    <div class="space-y-4">
      <div class="rounded-lg bg-muted/30 p-4">
        <For each={reviewSteps()}>
          {(step, stepIdx) => (
            <div
              class={cn(
                stepIdx() < reviewSteps().length - 1 && "mb-5 border-b border-border/50 pb-5",
              )}
            >
              <h3 class="mb-2 text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
                {step.step.title}
              </h3>
              <div class="space-y-2">
                <For
                  each={[...props.fields[step.step.id]].sort(
                    (a, b) => a.field.position_hint - b.field.position_hint,
                  )}
                >
                  {(field) => (
                    <div class="flex justify-between gap-4 border-b border-border/30 py-1.5 last:border-0">
                      <span class="text-xs text-muted-foreground">{field.field.title}</span>
                      <span class="max-w-[60%] text-right text-xs font-medium text-foreground">
                        {formatValue(field, props.formData[field.field.id])}
                      </span>
                    </div>
                  )}
                </For>
              </div>
            </div>
          )}
        </For>
      </div>
    </div>
  );
}

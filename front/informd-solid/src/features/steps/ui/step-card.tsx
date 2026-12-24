import { cn } from "@trieoh/ui-solid";
import { createMemo, Show } from "solid-js";
import ChevronLeft from "~icons/lucide/chevron-left";
import ChevronRight from "~icons/lucide/chevron-right";
import Pencil from "~icons/lucide/pencil";
import Plus from "~icons/lucide/plus";
import type { FieldI } from "@/features/fields/model";
import SortableFieldList from "@/features/fields/ui/sortable-field-list";
import type { StepI } from "../model";

export interface StepCardProps {
  step: StepI;
  fields?: FieldI[];
  active?: boolean;
  onClick?: (step: StepI) => void;
  onEdit?: (step: StepI) => void;
  onMoveLeft?: (step: StepI) => void;
  onMoveRight?: (step: StepI) => void;
  onAddField?: (step: StepI) => void;
  onEditField?: (field: FieldI) => void;
  onDeleteField?: (field: FieldI) => void;
  onReorderFields?: (step: StepI, fieldIds: string[]) => void;
  onFieldDragChange?: (dragging: boolean) => void;
  canMoveLeft?: boolean;
  canMoveRight?: boolean;
  class?: string;
}

const moveClass = (enabled: boolean) =>
  cn(
    "inline-flex p-0.5 rounded-xs transition-colors",
    enabled
      ? "text-muted-foreground hover:text-primary hover:bg-primary/5 cursor-pointer"
      : "text-muted-foreground/20 cursor-not-allowed",
  );

export function StepCard(props: StepCardProps) {
  const active = () => props.active ?? false;
  const canMoveLeft = () => props.canMoveLeft ?? true;
  const canMoveRight = () => props.canMoveRight ?? true;
  const sortedFields = createMemo(() =>
    [...(props.fields ?? [])].sort((a, b) => a.position_hint - b.position_hint),
  );

  return (
    <div
      onClick={() => props.onClick?.(props.step)}
      onKeyDown={(event) => {
        if (props.onClick && event.target === event.currentTarget && (event.key === "Enter" || event.key === " ")) {
          event.preventDefault();
          props.onClick(props.step);
        }
      }}
      tabindex={props.onClick ? 0 : -1}
      role={props.onClick ? "button" : undefined}
      aria-current={active() ? "true" : undefined}
      class={cn(
        "w-full flex flex-col text-left select-none outline-none",
        "rounded-sm border bg-card transition-all duration-300 ease-in-out",
        active()
          ? "border-primary shadow-[0_4px_28px_rgba(var(--primary),0.13)] opacity-100"
          : "border-border opacity-40 scale-[0.96] hover:opacity-55",
        props.onClick && active() && "cursor-default",
        props.onClick && !active() && "cursor-pointer",
        props.class,
      )}
    >
      {/* Header */}
      <div class="flex items-center justify-between gap-2 px-4 pt-4 pb-0">
        <div class="flex items-center gap-1">
          <Show when={active() && props.onMoveLeft}>
            {(onMoveLeft) => (
              <button
                type="button"
                tabindex={-1}
                onClick={(event) => {
                  event.stopPropagation();
                  onMoveLeft()(props.step);
                }}
                disabled={!canMoveLeft()}
                class={moveClass(canMoveLeft())}
                aria-label="Move step left"
              >
                <ChevronLeft class="size-3.5" />
              </button>
            )}
          </Show>
          <span
            class={cn(
              "text-[10px] font-bold tracking-[0.14em] uppercase transition-colors duration-300",
              active() ? "text-primary" : "text-muted-foreground",
            )}
          >
            Step {String(props.step.position_hint).padStart(2, "0")}
          </span>
          <Show when={active() && props.onMoveRight}>
            {(onMoveRight) => (
              <button
                type="button"
                tabindex={-1}
                onClick={(event) => {
                  event.stopPropagation();
                  onMoveRight()(props.step);
                }}
                disabled={!canMoveRight()}
                class={moveClass(canMoveRight())}
                aria-label="Move step right"
              >
                <ChevronRight class="size-3.5" />
              </button>
            )}
          </Show>
        </div>

        <Show when={active() && props.onEdit}>
          {(onEdit) => (
            <button
              type="button"
              tabindex={-1}
              onClick={(event) => {
                event.stopPropagation();
                onEdit()(props.step);
              }}
              class="inline-flex p-1 rounded-xs transition-colors text-muted-foreground hover:text-primary hover:bg-primary/5 cursor-pointer"
              aria-label="Edit step"
            >
              <Pencil class="size-[13px]" />
            </button>
          )}
        </Show>
      </div>

      {/* Title + description */}
      <div class="px-4 pt-2 pb-4">
        <p class="text-[18px] font-bold text-foreground leading-snug">{props.step.title}</p>
        <Show when={props.step.description}>
          {(description) => (
            <p class="text-xs text-muted-foreground leading-relaxed mt-1">{description()}</p>
          )}
        </Show>
      </div>

      {/* Fields table - only when active */}
      <Show when={active()}>
        <div onClick={(event) => event.stopPropagation()} class="border-t border-border">
          <SortableFieldList
            fields={sortedFields()}
            onEdit={props.onEditField}
            onDelete={props.onDeleteField}
            onReorder={(ids) => props.onReorderFields?.(props.step, ids)}
            onDragChange={(dragging) => props.onFieldDragChange?.(dragging)}
          />

          {/* Add field */}
          <Show when={props.onAddField}>
            {(onAddField) => (
              <div class="border-t border-border/50 px-4 py-3">
                <button
                  type="button"
                  tabindex={-1}
                  onClick={() => onAddField()(props.step)}
                  class="flex items-center gap-1.5 text-muted-foreground/50 hover:text-primary transition-colors duration-150 cursor-pointer"
                >
                  <div class="w-4 h-4 rounded-full border border-current flex items-center justify-center shrink-0">
                    <Plus class="size-[9px]" />
                  </div>
                  <span class="text-[11px] font-medium">Add Field</span>
                </button>
              </div>
            )}
          </Show>
        </div>
      </Show>
    </div>
  );
}

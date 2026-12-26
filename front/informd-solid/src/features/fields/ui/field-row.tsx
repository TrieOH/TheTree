import { dynamic, type JSX } from "@solidjs/web";
import { cn } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import Calendar from "~icons/lucide/calendar";
import CalendarClock from "~icons/lucide/calendar-clock";
import ChevronDown from "~icons/lucide/chevron-down";
import Clock from "~icons/lucide/clock";
import FileIcon from "~icons/lucide/file";
import GripVertical from "~icons/lucide/grip-vertical";
import Hash from "~icons/lucide/hash";
import Link from "~icons/lucide/link";
import Mail from "~icons/lucide/mail";
import Phone from "~icons/lucide/phone";
import Settings from "~icons/lucide/settings";
import TextIcon from "~icons/lucide/text";
import ToggleLeft from "~icons/lucide/toggle-left";
import Trash2 from "~icons/lucide/trash-2";
import type { FieldI } from "../model";

/** Pointer and keyboard wiring for the drag handle (see SortableFieldList). */
export interface FieldDragHandleProps {
  onPointerDown: (event: PointerEvent & { currentTarget: HTMLButtonElement }) => void;
  onKeyDown: (event: KeyboardEvent & { currentTarget: HTMLButtonElement }) => void;
}

export interface FieldRowProps {
  field: FieldI;
  onEdit?: (field: FieldI) => void;
  onDelete?: (field: FieldI) => void;
  dragHandle?: FieldDragHandleProps;
}

const actionClass =
  "inline-flex items-center justify-center p-1 rounded-xs text-muted-foreground/40 transition-colors cursor-pointer";

export default function FieldRow(props: FieldRowProps) {
  return (
    <div class="flex items-center gap-2 px-3.5 py-2.5 hover:bg-muted/20 transition-colors duration-100 group">
      <button
        type="button"
        tabindex={props.dragHandle ? 0 : -1}
        data-field-handle={props.field.id}
        onPointerDown={(event) => props.dragHandle?.onPointerDown(event)}
        onKeyDown={(event) => props.dragHandle?.onKeyDown(event)}
        class="shrink-0 inline-flex cursor-grab active:cursor-grabbing touch-none rounded-xs outline-none focus-visible:ring-2 focus-visible:ring-ring"
        aria-label={`Drag ${props.field.title}`}
        aria-keyshortcuts="ArrowUp ArrowDown"
      >
        <GripVertical class="size-5 text-muted-foreground/20 group-hover:text-muted-foreground/50 transition-colors" />
      </button>

      <TypeIcon type={props.field.type} />

      {/* label + key */}
      <div class="flex items-baseline gap-1.5 flex-1 min-w-0 overflow-hidden">
        <span class="text-[12px] font-medium text-foreground whitespace-nowrap overflow-hidden text-ellipsis shrink-0 max-w-[55%]">
          {props.field.title}
        </span>
        <span class="font-mono text-[10px] text-muted-foreground/50 whitespace-nowrap overflow-hidden text-ellipsis min-w-0">
          {props.field.key}
        </span>
      </div>

      <Show when={props.field.required}>
        <span class="shrink-0 text-[9px] font-bold tracking-widest uppercase text-primary/60 leading-none">
          req
        </span>
      </Show>

      <div class="flex items-center shrink-0">
        <Show when={props.onEdit}>
          {(onEdit) => (
            <button
              type="button"
              tabindex={-1}
              onClick={() => onEdit()(props.field)}
              class={cn(actionClass, "hover:text-primary hover:bg-primary/5")}
              aria-label={`Edit ${props.field.title}`}
            >
              <Settings class="size-[13px]" />
            </button>
          )}
        </Show>
        <Show when={props.onDelete}>
          {(onDelete) => (
            <button
              type="button"
              tabindex={-1}
              onClick={() => onDelete()(props.field)}
              class={cn(actionClass, "hover:text-destructive hover:bg-destructive/5")}
              aria-label={`Delete ${props.field.title}`}
            >
              <Trash2 class="size-[13px]" />
            </button>
          )}
        </Show>
      </div>
    </div>
  );
}

type IconComponent = (props: JSX.IntrinsicElements["svg"]) => JSX.Element;

function TypeIcon(props: { type: string }) {
  const label = () => props.type.charAt(0).toUpperCase() + props.type.slice(1);
  const Icon = dynamic(() => TYPE_ICON[props.type] ?? TextIcon);
  return (
    <span
      title={label()}
      class={cn("shrink-0 inline-flex", TYPE_COLOR[props.type] ?? "text-muted-foreground/30")}
    >
      <Icon class="size-[13px]" />
    </span>
  );
}

const TYPE_ICON: Record<string, IconComponent> = {
  string: TextIcon,
  email: Mail,
  int: Hash,
  float: Hash,
  bool: ToggleLeft,
  date: Calendar,
  time: Clock,
  datetime: CalendarClock,
  select: ChevronDown,
  file: FileIcon,
  phone: Phone,
  url: Link,
};

const TYPE_COLOR: Record<string, string> = {
  string: "text-blue-400 dark:text-blue-500",
  email: "text-violet-400 dark:text-violet-500",
  int: "text-amber-400 dark:text-amber-500",
  float: "text-amber-400 dark:text-amber-500",
  bool: "text-emerald-400 dark:text-emerald-500",
  date: "text-sky-400 dark:text-sky-500",
  time: "text-sky-400 dark:text-sky-500",
  datetime: "text-sky-400 dark:text-sky-500",
  select: "text-fuchsia-400 dark:text-fuchsia-500",
  file: "text-orange-400 dark:text-orange-500",
  phone: "text-teal-400 dark:text-teal-500",
  url: "text-rose-400 dark:text-rose-500",
};

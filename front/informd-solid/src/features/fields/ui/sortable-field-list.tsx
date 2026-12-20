import { cn } from "@trieoh/ui-solid";
import { createSignal, For, Show } from "solid-js";
import type { FieldI } from "../model";
import FieldRow from "./field-row";

/*
 * Hand-rolled replacement for @dnd-kit's vertical sortable list.
 *
 * Pointer (mouse, touch, pen): press the grip handle and move at least
 * DRAG_THRESHOLD px to start dragging (same activation distance as the React
 * PointerSensor). The dragged row follows the pointer; the rows it passes
 * slide out of the way. Releasing commits the new order through `onReorder`,
 * which the editor persists with a bulk edit. Escape or a cancelled pointer
 * aborts the drag.
 *
 * Keyboard: the grip handle is focusable; ArrowUp / ArrowDown move the field
 * one place and keep focus on its handle.
 */

const DRAG_THRESHOLD = 5;

interface DragSession {
  id: string;
  from: number;
  pointerId: number;
  startY: number;
  active: boolean;
  /** Row geometry captured when the drag activates (original order). */
  tops: number[];
  heights: number[];
  over: number;
  handle: HTMLButtonElement;
}

export interface SortableFieldListProps {
  /** Fields in display order. */
  fields: FieldI[];
  onEdit?: (field: FieldI) => void;
  onDelete?: (field: FieldI) => void;
  /** Called with the full list of ids in their new order. */
  onReorder?: (fieldIds: string[]) => void;
  /** Tells the parent a drag is running (the carousel pauses swiping). */
  onDragChange?: (dragging: boolean) => void;
}

export default function SortableFieldList(props: SortableFieldListProps) {
  let listRef: HTMLDivElement | undefined;
  const rows = new Map<string, HTMLDivElement>();
  // Imperative drag state lives in a plain variable (signal reads lag writes
  // until the next flush); the signals below only drive rendering.
  let session: DragSession | null = null;

  const [draggingId, setDraggingId] = createSignal<string | null>(null);
  const [offset, setOffset] = createSignal(0);
  const [fromIndex, setFromIndex] = createSignal(-1);
  const [overIndex, setOverIndex] = createSignal(-1);
  const [shift, setShift] = createSignal(0);

  const commit = (from: number, to: number) => {
    if (from === to || from < 0 || to < 0) return;
    const ids = props.fields.map((f) => f.id);
    const [moved] = ids.splice(from, 1);
    ids.splice(to, 0, moved);
    props.onReorder?.(ids);
  };

  const reset = () => {
    setDraggingId(null);
    setOffset(0);
    setFromIndex(-1);
    setOverIndex(-1);
    setShift(0);
  };

  const finish = (apply: boolean) => {
    const current = session;
    session = null;
    window.removeEventListener("keydown", onEscape, true);
    if (!current) return;
    current.handle.removeEventListener("pointermove", onPointerMove);
    current.handle.removeEventListener("pointerup", onPointerEnd);
    current.handle.removeEventListener("pointercancel", onPointerEnd);
    if (current.handle.hasPointerCapture(current.pointerId)) {
      current.handle.releasePointerCapture(current.pointerId);
    }
    if (!current.active) return;
    reset();
    props.onDragChange?.(false);
    if (apply) commit(current.from, current.over);
  };

  const onEscape = (event: KeyboardEvent) => {
    if (event.key !== "Escape" || !session?.active) return;
    event.preventDefault();
    event.stopPropagation();
    finish(false);
  };

  const activate = (current: DragSession) => {
    current.active = true;
    const ordered = props.fields.map((f) => rows.get(f.id));
    current.tops = ordered.map((el) => el?.getBoundingClientRect().top ?? 0);
    current.heights = ordered.map((el) => el?.getBoundingClientRect().height ?? 0);
    current.over = current.from;
    setDraggingId(current.id);
    setFromIndex(current.from);
    setOverIndex(current.from);
    setShift(current.heights[current.from] ?? 0);
    props.onDragChange?.(true);
  };

  /** Insertion index for the dragged row given its vertical offset. */
  const targetIndex = (current: DragSession, dy: number) => {
    const center = current.tops[current.from] + current.heights[current.from] / 2 + dy;
    let index = 0;
    for (let i = 0; i < current.tops.length; i++) {
      if (i === current.from) continue;
      if (current.tops[i] + current.heights[i] / 2 < center) index++;
    }
    return index;
  };

  const onPointerMove = (event: PointerEvent) => {
    const current = session;
    if (!current || event.pointerId !== current.pointerId) return;
    const dy = event.clientY - current.startY;
    if (!current.active) {
      if (Math.abs(dy) < DRAG_THRESHOLD) return;
      activate(current);
    }
    event.preventDefault();
    current.over = targetIndex(current, dy);
    setOffset(dy);
    setOverIndex(current.over);
  };

  const onPointerEnd = (event: PointerEvent) => {
    if (!session || event.pointerId !== session.pointerId) return;
    finish(event.type === "pointerup");
  };

  const startDrag = (field: FieldI, index: number) =>
    (event: PointerEvent & { currentTarget: HTMLButtonElement }) => {
      // Keep the carousel from treating this as a swipe.
      event.stopPropagation();
      if (event.pointerType === "mouse" && event.button !== 0) return;
      if (session) return;
      const handle = event.currentTarget;
      session = {
        id: field.id,
        from: index,
        pointerId: event.pointerId,
        startY: event.clientY,
        active: false,
        tops: [],
        heights: [],
        over: index,
        handle,
      };
      handle.setPointerCapture(event.pointerId);
      handle.addEventListener("pointermove", onPointerMove);
      handle.addEventListener("pointerup", onPointerEnd);
      handle.addEventListener("pointercancel", onPointerEnd);
      window.addEventListener("keydown", onEscape, true);
    };

  const moveWithKeyboard = (field: FieldI) =>
    (event: KeyboardEvent & { currentTarget: HTMLButtonElement }) => {
      if (event.key !== "ArrowUp" && event.key !== "ArrowDown") return;
      // Don't let the carousel (or the page) react to the arrow.
      event.preventDefault();
      event.stopPropagation();
      const from = props.fields.findIndex((f) => f.id === field.id);
      const to = event.key === "ArrowUp" ? from - 1 : from + 1;
      if (from === -1 || to < 0 || to >= props.fields.length) return;
      commit(from, to);
      // The row moves in the DOM; put focus back on its handle.
      requestAnimationFrame(() => {
        listRef
          ?.querySelector<HTMLButtonElement>(`[data-field-handle="${CSS.escape(field.id)}"]`)
          ?.focus();
      });
    };

  /** Translation of a row that is not being dragged. */
  const displacement = (index: number) => {
    const from = fromIndex();
    const over = overIndex();
    if (from < 0 || from === over) return 0;
    if (from < over && index > from && index <= over) return -shift();
    if (from > over && index >= over && index < from) return shift();
    return 0;
  };

  return (
    <div ref={(element) => (listRef = element)} class="flex flex-col divide-y divide-border/40">
      <Show
        when={props.fields.length > 0}
        fallback={
          <p class="px-4 py-5 text-center text-[11px] text-muted-foreground/40 italic">
            No fields yet
          </p>
        }
      >
        <For each={props.fields} keyed={(field) => field.id}>
          {(field, index) => {
            const isDragging = () => draggingId() === field().id;
            return (
              <div
                ref={(el) => {
                  rows.set(field().id, el);
                }}
                class={cn(
                  "relative bg-card",
                  isDragging() && "z-50 opacity-60",
                  draggingId() !== null && !isDragging() && "transition-transform duration-150",
                )}
                style={{
                  transform: `translate3d(0, ${isDragging() ? offset() : displacement(index())}px, 0)`,
                }}
              >
                <FieldRow
                  field={field()}
                  onEdit={props.onEdit}
                  onDelete={props.onDelete}
                  dragHandle={{
                    onPointerDown: (event) => startDrag(field(), index())(event),
                    onKeyDown: (event) => moveWithKeyboard(field())(event),
                  }}
                />
              </div>
            );
          }}
        </For>
      </Show>
    </div>
  );
}

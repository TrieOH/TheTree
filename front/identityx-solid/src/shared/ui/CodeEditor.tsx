import { cn } from "@trieoh/ui-solid";
import { createMemo, createUniqueId, For } from "solid-js";
import {
  indentEdit,
  newLineEdit,
  pairEdit,
  tokenLines,
  type CodeEdit,
  type CodeToken,
} from "./code-editing";

export interface CodeEditorHandle {
  /** Puts text around the selection, or around `placeholder` without one. */
  wrap: (before: string, after?: string, placeholder?: string) => void;
  /** Replaces everything; Ctrl+Z brings the old text back. */
  replace: (code: string) => void;
  /** Moves the caret there and brings it into view. */
  goTo: (offset: number) => void;
}

// The coloured text and the textarea on top of it must wrap at the same places.
const layout =
  "m-0 border-0 font-mono text-[13px] leading-6 whitespace-pre-wrap wrap-anywhere [tab-size:2] pointer-coarse:text-base";

/** A plain textarea over its own coloured text, with numbered lines. */
export function CodeEditor(props: {
  name: string;
  label: string;
  value: string;
  onInput: (value: string) => void;
  tokenize: (code: string) => CodeToken[];
  /** Close brackets and quotes while typing. */
  pairs?: boolean;
  /** Where to add text while the caret was never placed; the end otherwise. */
  startAt?: (code: string) => number;
  /** Line to point out, counted from 1. */
  errorLine?: number;
  invalid?: boolean;
  disabled?: boolean;
  /** Ctrl+letter shortcuts. */
  shortcuts?: Record<string, (() => void) | undefined>;
  ref?: (handle: CodeEditorHandle) => void;
  class?: string;
}) {
  const hintId = createUniqueId();
  let area!: HTMLTextAreaElement;
  let scroller!: HTMLDivElement;
  let leaving = false;
  let placed = false;

  const lines = createMemo(() => tokenLines(props.tokenize(props.value)));

  function apply(edit: CodeEdit) {
    area.focus({ preventScroll: true });
    if (edit.from !== edit.to || edit.text) {
      area.setSelectionRange(edit.from, edit.to);
      // The only way to change a textarea that Ctrl+Z can undo.
      const typed = edit.text
        ? document.execCommand?.("insertText", false, edit.text)
        : document.execCommand?.("delete");
      if (!typed) {
        area.setRangeText(edit.text, edit.from, edit.to, "end");
        area.dispatchEvent(new InputEvent("input", { bubbles: true }));
      }
    }
    area.setSelectionRange(...edit.select);
  }

  const firstCaret = () => props.startAt?.(area.value) ?? area.value.length;

  function goTo(offset: number) {
    area.focus({ preventScroll: true });
    area.setSelectionRange(offset, offset);
    const line = area.value.slice(0, offset).split("\n").length;
    const row = scroller.querySelector<HTMLElement>(`[data-line="${line}"]`);
    if (!row) return;
    scroller.scrollTop =
      row.offsetTop - (scroller.clientHeight - row.offsetHeight) / 2;
  }

  // oxlint-disable-next-line solid/reactivity -- the handle is given once
  props.ref?.({
    wrap: (before, after = "", placeholder = "") => {
      const start = placed ? area.selectionStart : firstCaret();
      const end = placed ? area.selectionEnd : start;
      const selected = area.value.slice(start, end) || placeholder;
      const from = start + before.length;
      apply({
        from: start,
        to: end,
        text: before + selected + after,
        select: [from, from + selected.length],
      });
    },
    replace: (code) => {
      const caret = Math.min(area.selectionStart, code.length);
      apply({
        from: 0,
        to: area.value.length,
        text: code,
        select: [caret, caret],
      });
    },
    goTo,
  });

  function handleKeyDown(event: KeyboardEvent) {
    if (event.isComposing) return;
    const { value, selectionStart: start, selectionEnd: end } = area;
    let edit: CodeEdit | undefined;

    if (event.key === "Escape") {
      leaving = true;
      return;
    }
    if (event.key === "Tab") {
      if (leaving) return;
      event.preventDefault();
      edit = indentEdit(value, start, end, event.shiftKey);
    } else if (event.key !== "Shift") {
      leaving = false;
      if (event.ctrlKey || event.metaKey || event.altKey) {
        const run =
          !event.altKey && props.shortcuts?.[event.key.toLowerCase()];
        if (!run) return;
        event.preventDefault();
        run();
        return;
      }
      if (event.key === "Enter") edit = newLineEdit(value, start, end);
      else if (props.pairs) edit = pairEdit(value, start, end, event.key);
    }

    if (!edit) return;
    event.preventDefault();
    apply(edit);
  }

  return (
    <div
      ref={(element) => {
        scroller = element;
      }}
      class={cn("custom-scrollbar relative overflow-y-auto", props.class)}
      style={{
        "--gutter": `calc(${Math.max(2, String(lines().length).length)}ch + 1.75rem)`,
      }}
    >
      <div class={cn(layout, "relative min-h-full")}>
        <pre
          aria-hidden="true"
          class={cn(layout, "pointer-events-none py-3 text-foreground")}
        >
          <For each={lines()} keyed={false}>
            {(line, index) => {
              const failed = () => props.errorLine === index + 1;
              return (
                <div
                  data-line={index + 1}
                  class={cn(
                    "relative min-h-6 pr-4 pl-(--gutter)",
                    failed() && "bg-destructive/10",
                  )}
                >
                  <span
                    class={cn(
                      "absolute inset-y-0 left-0 w-(--gutter) pr-4 text-right select-none",
                      failed()
                        ? "text-destructive"
                        : "text-muted-foreground/60",
                    )}
                  >
                    {index + 1}
                  </span>
                  <For each={line()} keyed={false}>
                    {(token) => <span class={token().cls}>{token().text}</span>}
                  </For>
                </div>
              );
            }}
          </For>
        </pre>
        <textarea
          ref={(element) => {
            area = element;
          }}
          name={props.name}
          aria-label={props.label}
          aria-describedby={hintId}
          aria-invalid={props.invalid ? "true" : undefined}
          spellcheck={false}
          autocapitalize="off"
          autocomplete="off"
          disabled={props.disabled}
          value={props.value}
          onKeyDown={handleKeyDown}
          onFocus={() => {
            placed = true;
          }}
          onBlur={() => {
            leaving = false;
          }}
          onInput={(event) => props.onInput(event.currentTarget.value)}
          class={cn(
            layout,
            "absolute inset-0 size-full resize-none overflow-hidden bg-transparent py-3 pr-4 pl-(--gutter) text-transparent caret-foreground outline-none selection:bg-accent/25 selection:text-transparent disabled:cursor-not-allowed",
          )}
        />
      </div>
      <p id={hintId} class="sr-only">
        Tab indents. Press Escape and then Tab to leave the editor.
      </p>
    </div>
  );
}

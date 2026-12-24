import { Show } from "solid-js";
import { Button } from "@trieoh/ui-solid";
import { createMemo, createSignal } from "solid-js";
import Bold from "~icons/lucide/bold";
import Check from "~icons/lucide/check";
import Copy from "~icons/lucide/copy";
import Heading2 from "~icons/lucide/heading-2";
import Italic from "~icons/lucide/italic";
import Link2 from "~icons/lucide/link-2";
import List from "~icons/lucide/list";

export function TosEditor(props: {
  value: string;
  onChange: (next: string) => void;
  disabled?: boolean;
}) {
  const [copied, setCopied] = createSignal(false);
  let textareaRef: HTMLTextAreaElement | undefined;
  let gutterRef: HTMLDivElement | undefined;

  const lineCount = createMemo(() =>
    Math.max(1, props.value.split("\n").length),
  );

  function syncScroll() {
    if (!textareaRef) return;
    if (gutterRef) {
      gutterRef.scrollTop = textareaRef.scrollTop;
    }
  }

  function wrapSelection(before: string, after: string, placeholder: string) {
    const el = textareaRef;
    const value = props.value;
    if (!el) {
      props.onChange(`${value}${before}${placeholder}${after}`);
      return;
    }
    const start = el.selectionStart ?? value.length;
    const end = el.selectionEnd ?? value.length;
    const selected = value.slice(start, end) || placeholder;
    const next = `${value.slice(0, start)}${before}${selected}${after}${value.slice(end)}`;
    props.onChange(next);
    queueMicrotask(() => {
      el.focus();
      const selStart = start + before.length;
      el.setSelectionRange(selStart, selStart + selected.length);
    });
  }

  function handleKeyDown(e: KeyboardEvent) {
    const el = textareaRef;
    if (!el) return;

    if (e.key === "Tab") {
      e.preventDefault();
      const start = el.selectionStart;
      const end = el.selectionEnd;
      const value = props.value;
      props.onChange(`${value.slice(0, start)}  ${value.slice(end)}`);
      queueMicrotask(() => el.setSelectionRange(start + 2, start + 2));
      return;
    }

    if (e.key === "Enter") {
      const start = el.selectionStart;
      const end = el.selectionEnd;
      const value = props.value;
      const lineStart = value.lastIndexOf("\n", start - 1) + 1;
      const indent = /^(\s*)/.exec(value.slice(lineStart, start))?.[1] ?? "";
      e.preventDefault();
      const insertion = `\n${indent}`;
      props.onChange(`${value.slice(0, start)}${insertion}${value.slice(end)}`);
      queueMicrotask(() => {
        const pos = start + insertion.length;
        el.setSelectionRange(pos, pos);
      });
    }
  }

  async function copyContent() {
    await navigator.clipboard.writeText(props.value);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  }

  return (
    <div class="flex flex-col overflow-hidden rounded-lg border border-border bg-background/20">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-background/40 px-2.5 py-1.5">
        <div class="flex items-center gap-0.5">
          <Button
            type="button"
            variant="ghost"
            size="sm"
            aria-label="Insert heading"
            disabled={props.disabled}
            class="size-7 p-0"
            onClick={() => wrapSelection("## ", "", "Section title")}
          >
            <Heading2 class="size-3.5" aria-hidden="true" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            aria-label="Bold"
            disabled={props.disabled}
            class="size-7 p-0"
            onClick={() => wrapSelection("**", "**", "bold text")}
          >
            <Bold class="size-3.5" aria-hidden="true" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            aria-label="Italic"
            disabled={props.disabled}
            class="size-7 p-0"
            onClick={() => wrapSelection("*", "*", "italic text")}
          >
            <Italic class="size-3.5" aria-hidden="true" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            aria-label="Insert list"
            disabled={props.disabled}
            class="size-7 p-0"
            onClick={() => wrapSelection("- ", "", "List item")}
          >
            <List class="size-3.5" aria-hidden="true" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            aria-label="Insert link"
            disabled={props.disabled}
            class="size-7 p-0"
            onClick={() => wrapSelection("[", "](https://)", "link text")}
          >
            <Link2 class="size-3.5" aria-hidden="true" />
          </Button>
        </div>

        <Button
          type="button"
          variant="ghost"
          size="sm"
          class="px-2 text-xs"
          onClick={() => void copyContent()}
        >
          <Show
            when={copied()}
            fallback={<Copy class="size-3.5" aria-hidden="true" />}
          >
            <Check class="size-3.5 text-emerald-500" aria-hidden="true" />
          </Show>
          {copied() ? "Copied" : "Copy"}
        </Button>
      </div>

      <div class="relative flex h-95 overflow-hidden font-mono text-xs leading-6">
        <div
          ref={(el) => {
            gutterRef = el;
          }}
          aria-hidden="true"
          class="w-10 shrink-0 select-none overflow-hidden border-r border-border/60 bg-background/40 py-3 pr-2.5 text-right text-xs text-muted-foreground/60"
        >
          {Array.from({ length: lineCount() }, (_, i) => (
            <div>{i + 1}</div>
          ))}
        </div>

        <div class="relative min-w-0 flex-1 overflow-hidden">
          <textarea
            ref={(el) => {
              textareaRef = el;
            }}
            aria-label="Terms of service content"
            spellcheck={false}
            disabled={props.disabled}
            value={props.value}
            onInput={(e) => props.onChange(e.currentTarget.value)}
            onScroll={syncScroll}
            onKeyDown={handleKeyDown}
            class="absolute inset-0 h-full w-full resize-none overflow-auto whitespace-pre-wrap wrap-break-word bg-transparent p-3 font-mono text-xs leading-6 text-foreground outline-none selection:bg-accent/25"
          />
        </div>
      </div>
    </div>
  );
}

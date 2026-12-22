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

function escapeHtml(text: string): string {
  return text
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;");
}

function highlightTag(rawTag: string): string {
  return rawTag.replace(
    /^(&lt;\/?)([\w-]+)([\s\S]*?)(\/?&gt;)$/,
    (_m, open: string, name: string, rest: string, close: string) => {
      const highlightedRest = rest.replace(
        /([\w:-]+)(=)("[^"]*"|'[^']*')/g,
        '<span class="text-violet-600 dark:text-violet-400">$1</span>$2<span class="text-emerald-600 dark:text-emerald-400">$3</span>',
      );
      return `<span class="text-muted-foreground">${open}</span><span class="text-sky-600 dark:text-sky-400">${name}</span>${highlightedRest}<span class="text-muted-foreground">${close}</span>`;
    },
  );
}

const HTML_TOKEN_RE = /(<!--[\s\S]*?-->|<\/?[\w-]+(?:\s+[^<>]*)?\/?>)/g;

function highlightHtml(source: string): string {
  let out = "";
  let lastIndex = 0;
  for (const match of source.matchAll(HTML_TOKEN_RE)) {
    const idx = match.index ?? 0;
    if (idx > lastIndex) {
      out += escapeHtml(source.slice(lastIndex, idx));
    }
    const token = match[0];
    if (token.startsWith("<!--")) {
      out += `<span class="italic text-muted-foreground/70">${escapeHtml(token)}</span>`;
    } else {
      out += highlightTag(escapeHtml(token));
    }
    lastIndex = idx + token.length;
  }
  if (lastIndex < source.length) {
    out += escapeHtml(source.slice(lastIndex));
  }
  return out;
}

export function TosEditor(props: {
  value: string;
  onChange: (next: string) => void;
  disabled?: boolean;
}) {
  const [copied, setCopied] = createSignal(false);
  let textareaRef: HTMLTextAreaElement | undefined;
  let preRef: HTMLPreElement | undefined;
  let gutterRef: HTMLDivElement | undefined;

  const lineCount = createMemo(() =>
    Math.max(1, props.value.split("\n").length),
  );
  const highlighted = createMemo(() => `${highlightHtml(props.value)}\n`);

  function syncScroll() {
    if (!textareaRef) return;
    if (preRef) {
      preRef.scrollTop = textareaRef.scrollTop;
      preRef.scrollLeft = textareaRef.scrollLeft;
    }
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
            onClick={() => wrapSelection("<h2>", "</h2>", "Section title")}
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
            onClick={() => wrapSelection("<strong>", "</strong>", "bold text")}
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
            onClick={() => wrapSelection("<em>", "</em>", "italic text")}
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
            onClick={() =>
              wrapSelection("<ul>\n  <li>", "</li>\n</ul>", "List item")
            }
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
            onClick={() =>
              wrapSelection('<a href="https://">', "</a>", "link text")
            }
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
          <pre
            ref={(el) => {
              preRef = el;
            }}
            aria-hidden="true"
            class="pointer-events-none m-0 h-full w-full overflow-hidden whitespace-pre-wrap wrap-break-word p-3 font-mono text-xs leading-6 text-foreground"
            innerHTML={highlighted()}
          />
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
            class="absolute inset-0 h-full w-full resize-none overflow-auto whitespace-pre-wrap wrap-break-word bg-transparent p-3 font-mono text-xs leading-6 text-transparent caret-foreground outline-none selection:bg-accent/25"
          />
        </div>
      </div>
    </div>
  );
}

import { Badge, Button, cn, CopyButton } from "@trieoh/ui-solid";
import { createMemo, Show } from "solid-js";
import WandSparkles from "~icons/lucide/wand-sparkles";

interface HighlightToken {
  text: string;
  cls: string;
}

const TOKEN_RE =
  /("(?:\\u[a-fA-F0-9]{4}|\\[^u]|[^\\"])*"(\s*:)?|\b(?:true|false|null)\b|-?\d+(?:\.\d*)?(?:[eE][+-]?\d+)?|[{}[\],:])/g;

function tokenizeJson(code: string): HighlightToken[] {
  const tokens: HighlightToken[] = [];
  let last = 0;
  for (const match of code.matchAll(TOKEN_RE)) {
    const idx = match.index ?? 0;
    if (idx > last) {
      tokens.push({ text: code.slice(last, idx), cls: "" });
    }
    const raw = match[0];
    let cls = "text-muted-foreground";
    if (raw.startsWith('"')) {
      cls = match[2]
        ? "text-sky-400 light:text-sky-700"
        : "text-emerald-400 light:text-emerald-700";
    } else if (raw === "true" || raw === "false") {
      cls = "text-amber-400 light:text-amber-700";
    } else if (raw === "null") {
      cls = "text-rose-400 light:text-rose-700";
    } else if (/^-?\d/.test(raw)) {
      cls = "text-violet-400 light:text-violet-700";
    }
    tokens.push({ text: raw, cls });
    last = idx + raw.length;
  }
  if (last < code.length) {
    tokens.push({ text: code.slice(last), cls: "" });
  }
  return tokens;
}

export function JsonEditor(props: {
  value: string;
  disabled?: boolean;
  error?: string;
  onInput: (value: string) => void;
}) {
  let preRef: HTMLPreElement | undefined;
  let gutterRef: HTMLDivElement | undefined;

  const validation = createMemo(() => {
    try {
      const parsed = JSON.parse(props.value) as unknown;
      if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
        return { valid: false, message: "Root value must be a JSON object." };
      }
      return { valid: true, message: "" };
    } catch (err) {
      return {
        valid: false,
        message: err instanceof Error ? err.message : "Invalid JSON",
      };
    }
  });

  const lineCount = createMemo(() => props.value.split("\n").length);
  const tokens = createMemo(() => tokenizeJson(props.value));

  function syncScroll(el: HTMLTextAreaElement) {
    if (preRef) {
      preRef.scrollTop = el.scrollTop;
      preRef.scrollLeft = el.scrollLeft;
    }
    if (gutterRef) {
      gutterRef.scrollTop = el.scrollTop;
    }
  }

  function format() {
    try {
      const parsed = JSON.parse(props.value) as unknown;
      props.onInput(JSON.stringify(parsed, null, 2));
    } catch {
      // Validation badge already shows the syntax error.
    }
  }

  function handleKeyDown(
    event: KeyboardEvent & { currentTarget: HTMLTextAreaElement },
  ) {
    const el = event.currentTarget;
    const start = el.selectionStart ?? 0;
    const end = el.selectionEnd ?? 0;
    const val = el.value;

    if (event.key === "Tab") {
      event.preventDefault();
      const next = val.slice(0, start) + "  " + val.slice(end);
      props.onInput(next);
      queueMicrotask(() => el.setSelectionRange(start + 2, start + 2));
      return;
    }

    if (event.key === "Enter") {
      event.preventDefault();
      const lineStart = val.lastIndexOf("\n", start - 1) + 1;
      const line = val.slice(lineStart, start);
      const baseIndent = line.match(/^\s*/)?.[0] ?? "";
      const prevChar = val[start - 1];
      const extra = prevChar === "{" || prevChar === "[" ? "  " : "";
      const insert = "\n" + baseIndent + extra;
      const next = val.slice(0, start) + insert + val.slice(end);
      props.onInput(next);
      const caret = start + insert.length;
      queueMicrotask(() => el.setSelectionRange(caret, caret));
    }
  }

  const displayError = () =>
    props.error || (!validation().valid ? validation().message : "");

  return (
    <div class="flex flex-col">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-background/30 px-4 py-2.5">
        <div class="flex items-center gap-2">
          <Badge variant={validation().valid ? "success" : "destructive"}>
            {validation().valid ? "Valid JSON" : "Syntax error"}
          </Badge>
          <span class="text-xs text-muted-foreground">
            {lineCount()} {lineCount() === 1 ? "line" : "lines"}
          </span>
        </div>
        <div class="flex items-center gap-1.5">
          <Button
            type="button"
            size="sm"
            variant="ghost"
            disabled={props.disabled || !validation().valid}
            onClick={format}
          >
            <WandSparkles class="size-3.5" aria-hidden="true" />
            Format
          </Button>
          <CopyButton
            text={props.value}
            label="Copy JSON"
            copiedLabel="Copied"
          />
        </div>
      </div>

      <div class="relative flex h-80 overflow-hidden bg-background/60 font-mono text-xs leading-6">
        <div
          ref={(el) => {
            gutterRef = el;
          }}
          aria-hidden="true"
          class="w-11 shrink-0 overflow-hidden border-r border-border/60 bg-background/40 py-3 pr-2.5 text-right text-muted-foreground/50 select-none"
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
            class="pointer-events-none absolute inset-0 m-0 overflow-hidden whitespace-pre p-3 font-mono text-xs leading-6"
          >
            {tokens().map((t) => (
              <span class={t.cls}>{t.text}</span>
            ))}
            {"\n"}
          </pre>
          <textarea
            name="schema_json"
            spellcheck={false}
            autocapitalize="off"
            autocomplete="off"
            disabled={props.disabled}
            value={props.value}
            onScroll={(e) => syncScroll(e.currentTarget)}
            onKeyDown={handleKeyDown}
            onInput={(e) => props.onInput(e.currentTarget.value)}
            class={cn(
              "relative z-10 h-full w-full resize-none overflow-auto whitespace-pre bg-transparent p-3 font-mono text-xs leading-6 text-transparent caret-foreground outline-none selection:bg-accent/25",
            )}
          />
        </div>
      </div>

      <Show when={displayError()}>
        <div class="border-t border-destructive/20 bg-destructive/10 px-4 py-2 font-mono text-xs text-destructive">
          {displayError()}
        </div>
      </Show>
    </div>
  );
}

import { dynamic, type JSX } from "@solidjs/web";
import { createMemo, For } from "solid-js";
import { cn } from "./lib/cn";

type Block =
  | { type: "heading"; level: number; text: string }
  | { type: "paragraph"; text: string }
  | { type: "quote"; text: string }
  | { type: "list"; ordered: boolean; start: number; items: ListItem[] }
  | { type: "pre"; text: string }
  | { type: "rule" };

interface ListItem {
  text: string;
  depth: number;
}

const HEADING = /^(#{1,6})\s+(.+?)\s*#*$/;
const RULE = /^\s*([-*_])(?:\s*\1){2,}\s*$/;
const LIST_ITEM = /^(\s*)(?:[-*+]|(\d+)[.)])\s+(.*)$/;
const QUOTE = /^\s*>\s?(.*)$/;
const FENCE = /^\s*(```|~~~)/;
const TABLE_ROW = /^\s*\|/;

/** Wrapped lines flow together; two trailing spaces or a backslash keep the break. */
function joinLines(lines: string[]): string {
  return lines
    .map((line, index) => {
      if (index === lines.length - 1) return line.trim();
      const breaks = /(?: {2,}|\\)$/.test(line);
      return line.replace(/\\$/, "").trim() + (breaks ? "\n" : " ");
    })
    .join("");
}

function parseBlocks(source: string): Block[] {
  const lines = source.replace(/\r\n?/g, "\n").split("\n");
  const blocks: Block[] = [];
  let paragraph: string[] = [];

  const flush = () => {
    if (paragraph.length)
      blocks.push({ type: "paragraph", text: joinLines(paragraph) });
    paragraph = [];
  };
  const takeWhile = (start: number, test: (line: string) => boolean) => {
    let end = start;
    while (end < lines.length && test(lines[end])) end++;
    return end;
  };

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const heading = HEADING.exec(line);
    const item = LIST_ITEM.exec(line);

    if (!line.trim()) {
      flush();
    } else if (FENCE.test(line)) {
      flush();
      const end = takeWhile(i + 1, (next) => !FENCE.test(next));
      blocks.push({ type: "pre", text: lines.slice(i + 1, end).join("\n") });
      i = end;
    } else if (heading) {
      flush();
      blocks.push({
        type: "heading",
        level: heading[1].length,
        text: heading[2],
      });
    } else if (RULE.test(line)) {
      flush();
      blocks.push({ type: "rule" });
    } else if (TABLE_ROW.test(line)) {
      flush();
      const end = takeWhile(i, (next) => TABLE_ROW.test(next));
      blocks.push({ type: "pre", text: lines.slice(i, end).join("\n") });
      i = end - 1;
    } else if (QUOTE.test(line)) {
      flush();
      const end = takeWhile(i, (next) => QUOTE.test(next));
      const quoted = lines.slice(i, end).map((l) => QUOTE.exec(l)?.[1] ?? "");
      blocks.push({ type: "quote", text: joinLines(quoted) });
      i = end - 1;
    } else if (item) {
      flush();
      const ordered = item[2] !== undefined;
      const depth = Math.min(3, Math.floor(item[1].length / 2));
      const last = blocks.at(-1);
      const entry = { text: item[3], depth };
      // A blank line between items doesn't end the list.
      if (last?.type === "list" && (last.ordered === ordered || depth > 0))
        last.items.push(entry);
      else
        blocks.push({
          type: "list",
          ordered,
          start: Number(item[2] ?? 1),
          items: [entry],
        });
    } else {
      const last = blocks.at(-1);
      const continuesItem =
        !paragraph.length &&
        last?.type === "list" &&
        Boolean(lines[i - 1]?.trim());
      if (continuesItem) last.items[last.items.length - 1].text += " " + line.trim();
      else paragraph.push(line);
    }
  }
  flush();
  return blocks;
}

const INLINE =
  /\\([\\`*_[\]()#+\-.!>])|`([^`]+)`|\*\*(.+?)\*\*|(?<!\w)__(.+?)__(?!\w)|\*([^*\s](?:[^*]*[^*\s])?)\*|(?<!\w)_([^_\s](?:[^_]*[^_\s])?)_(?!\w)|\[([^\]]+)\]\(([^)\s]+)\)/g;

/** Only web, mail and same-site links; anything else stays plain text. */
function safeHref(href: string): string | undefined {
  return /^(?:https?:\/\/|mailto:|#|\/(?!\/))/i.test(href) ? href : undefined;
}

function renderInline(text: string): JSX.Element[] {
  const out: JSX.Element[] = [];
  let cursor = 0;
  for (const match of text.matchAll(INLINE)) {
    if (match.index > cursor) out.push(text.slice(cursor, match.index));
    cursor = match.index + match[0].length;
    const [, escaped, code, bold, boldAlt, italic, italicAlt, label, href] =
      match;
    if (escaped) out.push(escaped);
    else if (code)
      out.push(
        <code class="rounded bg-muted px-1 py-0.5 font-mono text-[0.9em] text-foreground">
          {code}
        </code>,
      );
    else if (bold ?? boldAlt)
      out.push(
        <strong class="font-semibold text-foreground">
          {renderInline(bold ?? boldAlt)}
        </strong>,
      );
    else if (italic ?? italicAlt)
      out.push(<em>{renderInline(italic ?? italicAlt)}</em>);
    else {
      const url = safeHref(href);
      const external = url ? /^https?:/i.test(url) : false;
      out.push(
        url ? (
          <a
            href={url}
            target={external ? "_blank" : undefined}
            rel={external ? "noreferrer" : undefined}
            class="font-medium text-foreground underline decoration-muted-foreground/50 underline-offset-4 transition-colors hover:decoration-current"
          >
            {renderInline(label)}
          </a>
        ) : (
          label
        ),
      );
    }
  }
  if (cursor < text.length) out.push(text.slice(cursor));
  return out;
}

const headingClasses: Record<number, string> = {
  1: "text-xl",
  2: "text-lg",
  3: "text-base",
};

function renderBlock(block: Block): JSX.Element {
  switch (block.type) {
    case "heading": {
      // The page owns the h1, so the document's headings start one level down.
      const Heading = dynamic(
        () => `h${Math.min(6, block.level + 1)}` as "h2",
      );
      return (
        <Heading
          class={cn(
            "mt-8 font-heading font-semibold tracking-tight text-foreground first:mt-0",
            headingClasses[block.level] ?? "text-sm",
          )}
        >
          {renderInline(block.text)}
        </Heading>
      );
    }
    case "list": {
      const List = dynamic(() => (block.ordered ? "ol" : "ul") as "ol");
      return (
        <List
          start={block.ordered && block.start !== 1 ? block.start : undefined}
          class={cn(
            "space-y-1.5 pl-5 marker:text-muted-foreground",
            block.ordered ? "list-decimal" : "list-disc",
          )}
        >
          <For each={block.items}>
            {(item) => (
              <li
                class="pl-1"
                style={{ "margin-left": `${item.depth * 1.25}rem` }}
              >
                {renderInline(item.text)}
              </li>
            )}
          </For>
        </List>
      );
    }
    case "quote":
      return (
        <blockquote class="border-l-2 border-border pl-4 whitespace-pre-line">
          {renderInline(block.text)}
        </blockquote>
      );
    case "pre":
      return (
        <pre class="overflow-x-auto rounded-lg border border-border bg-muted/40 p-3 font-mono text-xs">
          {block.text}
        </pre>
      );
    case "rule":
      return <hr class="border-border" />;
    default:
      return <p class="whitespace-pre-line">{renderInline(block.text)}</p>;
  }
}

export interface MarkdownProps {
  source: string;
  class?: string;
}

/**
 * Reads a Markdown document, like the terms of a project: headings, lists,
 * quotes, emphasis, code and links. It builds elements and never parses HTML,
 * so untrusted text is safe. Tables stay as they were written.
 */
export function Markdown(props: MarkdownProps) {
  const blocks = createMemo(() => parseBlocks(props.source));
  return (
    <div
      class={cn(
        "space-y-4 text-sm leading-relaxed text-muted-foreground wrap-break-word",
        props.class,
      )}
    >
      <For each={blocks()}>{(block) => renderBlock(block)}</For>
    </div>
  );
}

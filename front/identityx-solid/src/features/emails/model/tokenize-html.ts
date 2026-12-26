import type { CodeToken } from "@/shared/ui/code-editing";

const TAG = "text-sky-400 light:text-sky-700";
const ATTRIBUTE = "text-violet-400 light:text-violet-700";
const STRING = "text-emerald-400 light:text-emerald-700";
const VARIABLE = "rounded-sm bg-accent/15 text-accent";
const QUIET = "text-muted-foreground";

const PART =
  /(<!--[\s\S]*?(?:-->|$)|<!doctype[^>]*>)|(<\/?[a-z][\w:-]*)((?:"[^"]*"|'[^']*'|[^"'>])*)(\/?>)?/gi;
const ATTRIBUTES = /([\w:@-]+)(\s*=\s*)?("[^"]*"|'[^']*')?/g;
const VARIABLES = /\{\{[^{}]*\}\}/g;

/** HTML with its `{{.Variables}}` standing out, wherever they are. */
export function tokenizeHtml(code: string): CodeToken[] {
  const tokens: CodeToken[] = [];
  const add = (text: string | undefined, cls: string) => {
    if (!text) return;
    let last = 0;
    for (const match of text.matchAll(VARIABLES)) {
      if (match.index > last)
        tokens.push({ text: text.slice(last, match.index), cls });
      tokens.push({ text: match[0], cls: VARIABLE });
      last = match.index + match[0].length;
    }
    if (last < text.length) tokens.push({ text: text.slice(last), cls });
  };

  let last = 0;
  for (const match of code.matchAll(PART)) {
    const [text, quiet, name, attributes, close] = match;
    add(code.slice(last, match.index), "");
    last = match.index + text.length;
    add(quiet, QUIET);
    add(name, TAG);
    let read = 0;
    for (const attribute of (attributes ?? "").matchAll(ATTRIBUTES)) {
      add(attributes.slice(read, attribute.index), QUIET);
      read = attribute.index + attribute[0].length;
      add(attribute[1], ATTRIBUTE);
      add(attribute[2], QUIET);
      add(attribute[3], STRING);
    }
    add(attributes?.slice(read), QUIET);
    add(close, TAG);
  }
  add(code.slice(last), "");
  return tokens;
}

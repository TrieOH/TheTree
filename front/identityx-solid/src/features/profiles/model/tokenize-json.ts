import type { CodeToken } from "@/shared/ui/code-editing";

const TOKEN =
  /("(?:\\.|[^\\"\n])*"?)(\s*:)?|\b(?:true|false|null)\b|-?\d+(?:\.\d*)?(?:[eE][+-]?\d+)?|[{}[\],:]/g;

const KEY = "text-sky-400 light:text-sky-700";
const STRING = "text-emerald-400 light:text-emerald-700";
const LITERAL = "text-amber-400 light:text-amber-700";
const NUMBER = "text-violet-400 light:text-violet-700";
const PUNCTUATION = "text-muted-foreground";

export function tokenizeJson(code: string): CodeToken[] {
  const tokens: CodeToken[] = [];
  const add = (text: string, cls: string) => {
    if (text) tokens.push({ text, cls });
  };
  let last = 0;
  for (const match of code.matchAll(TOKEN)) {
    const [text, string, colon] = match;
    add(code.slice(last, match.index), "");
    last = match.index + text.length;
    if (string) {
      add(string, colon ? KEY : STRING);
      add(colon ?? "", PUNCTUATION);
    } else if (/^[tfn]/.test(text)) add(text, LITERAL);
    else add(text, /^[-\d]/.test(text) ? NUMBER : PUNCTUATION);
  }
  add(code.slice(last), "");
  return tokens;
}

import { Match } from "effect";
interface HighlightToken {
  text: string;
  cls: string;
}

const TOKEN_RE =
  /("(?:\\u[a-fA-F0-9]{4}|\\[^u]|[^\\"])*"(\s*:)?|\b(?:true|false|null)\b|-?\d+(?:\.\d*)?(?:[eE][+-]?\d+)?|[{}[\],:])/g;

const tokenColor = Match.type<string>().pipe(
  Match.when(
    (text) => text.endsWith(":") && text.startsWith('"'),
    () => "text-sky-400 light:text-sky-700",
  ),
  Match.when(
    (text) => text.startsWith('"'),
    () => "text-emerald-400 light:text-emerald-700",
  ),
  Match.whenOr("true", "false", () => "text-amber-400 light:text-amber-700"),
  Match.when("null", () => "text-rose-400 light:text-rose-700"),
  Match.when(
    (text) => /^-?\d/.test(text),
    () => "text-violet-400 light:text-violet-700",
  ),
  Match.orElse(() => "text-muted-foreground"),
);

export function tokenizeJson(code: string): HighlightToken[] {
  const tokens: HighlightToken[] = [];
  let last = 0;
  for (const match of code.matchAll(TOKEN_RE)) {
    const idx = match.index ?? 0;
    if (idx > last) {
      tokens.push({ text: code.slice(last, idx), cls: "" });
    }
    const raw = match[0];
    tokens.push({ text: raw, cls: tokenColor(raw) });
    last = idx + raw.length;
  }
  if (last < code.length) {
    tokens.push({ text: code.slice(last), cls: "" });
  }
  return tokens;
}

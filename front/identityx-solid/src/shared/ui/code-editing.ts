export interface CodeToken {
  text: string;
  cls: string;
}

/** What an edit puts in place of `from`–`to`, and what stays selected after it. */
export interface CodeEdit {
  from: number;
  to: number;
  text: string;
  select: [start: number, end: number];
}

const INDENT = "  ";
const CLOSER: Record<string, string> = { "{": "}", "[": "]", '"': '"' };

/** One list of tokens per line, so a line only redraws when it changes. */
export function tokenLines(tokens: readonly CodeToken[]): CodeToken[][] {
  const lines: CodeToken[][] = [[]];
  for (const token of tokens) {
    token.text.split("\n").forEach((text, index) => {
      if (index > 0) lines.push([]);
      if (text) lines[lines.length - 1].push({ text, cls: token.cls });
    });
  }
  return lines;
}

const lineStart = (code: string, at: number) =>
  code.lastIndexOf("\n", at - 1) + 1;

/** Whether `at` is inside a string that opened earlier on its line. */
function insideString(code: string, at: number) {
  const before = code.slice(lineStart(code, at), at).replace(/\\./g, "");
  return before.split('"').length % 2 === 0;
}

/** Tab over several lines moves all of them; otherwise it adds spaces. */
export function indentEdit(
  code: string,
  start: number,
  end: number,
  outdent: boolean,
): CodeEdit | undefined {
  if (!outdent && !code.slice(start, end).includes("\n")) {
    const caret = start + INDENT.length;
    return { from: start, to: end, text: INDENT, select: [caret, caret] };
  }

  const from = lineStart(code, start);
  const lines = code.slice(from, end).split("\n");
  const moved = lines.map((line) => {
    if (outdent) return line.replace(/^ {1,2}|^\t/, "");
    return line ? INDENT + line : line;
  });
  const text = moved.join("\n");
  if (text === lines.join("\n")) return;
  const first = moved[0].length - lines[0].length;
  return {
    from,
    to: end,
    text,
    select: [Math.max(from, start + first), from + text.length],
  };
}

/** Enter keeps the indentation and opens up an empty pair of brackets. */
export function newLineEdit(
  code: string,
  start: number,
  end: number,
): CodeEdit {
  const indent =
    /^[ \t]*/.exec(code.slice(lineStart(code, start), start))?.[0] ?? "";
  const opener = code[start - 1];
  const opens = opener === "{" || opener === "[";
  const text = "\n" + indent + (opens ? INDENT : "");
  const caret = start + text.length;
  const splits = opens && code[end] === CLOSER[opener];
  return {
    from: start,
    to: end,
    text: splits ? `${text}\n${indent}` : text,
    select: [caret, caret],
  };
}

/** Closes brackets and quotes as they are typed, and steps over the closers. */
export function pairEdit(
  code: string,
  start: number,
  end: number,
  key: string,
): CodeEdit | undefined {
  const next = code[end] ?? "";

  if (key === "Backspace") {
    const opener = code[start - 1] ?? "";
    if (start !== end || !next || CLOSER[opener] !== next) return;
    return {
      from: start - 1,
      to: end + 1,
      text: "",
      select: [start - 1, start - 1],
    };
  }

  const quoted = insideString(code, start);
  const steps = key === '"' ? quoted : (key === "}" || key === "]") && !quoted;
  if (steps && start === end && next === key && code[start - 1] !== "\\")
    return { from: start, to: end, text: "", select: [start + 1, start + 1] };

  const closer = CLOSER[key];
  if (!closer) return;
  const selected = code.slice(start, end);
  if (!selected && (quoted || (next && !/[\s,\]}]/.test(next)))) return;
  return {
    from: start,
    to: end,
    text: key + selected + closer,
    select: [start + 1, end + 1],
  };
}

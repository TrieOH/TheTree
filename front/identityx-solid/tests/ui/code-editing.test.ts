import { describe, expect, it } from "vitest";
import {
  indentEdit,
  newLineEdit,
  pairEdit,
  tokenLines,
  type CodeEdit,
} from "@/shared/ui/code-editing";

/** `|` marks the caret, or both ends of the selection. */
function read(marked: string) {
  const start = marked.indexOf("|");
  const end = marked.lastIndexOf("|");
  return {
    code: marked.replaceAll("|", ""),
    start,
    end: end > start ? end - 1 : start,
  };
}
function show(code: string, edit?: CodeEdit) {
  if (!edit) return undefined;
  const next = code.slice(0, edit.from) + edit.text + code.slice(edit.to);
  const [start, end] = edit.select;
  return start === end
    ? `${next.slice(0, start)}|${next.slice(start)}`
    : `${next.slice(0, start)}|${next.slice(start, end)}|${next.slice(end)}`;
}
const press = (marked: string, key: string) => {
  const { code, start, end } = read(marked);
  if (key === "Tab") return show(code, indentEdit(code, start, end, false));
  if (key === "Shift+Tab")
    return show(code, indentEdit(code, start, end, true));
  if (key === "Enter") return show(code, newLineEdit(code, start, end));
  return show(code, pairEdit(code, start, end, key));
};

describe("typing in the code editor", () => {
  it.each([
    ["Tab", "a|b", "a  |b"],
    ["Tab", "{\n|a\nb|\n}", "{\n  |a\n  b|\n}"],
    ["Shift+Tab", "    a|", "  a|"],
    ["Shift+Tab", "|  a\n  b|", "|a\nb|"],
    ["Shift+Tab", "a|", undefined],
    ["Enter", "  a|", "  a\n  |"],
    ["Enter", "  {|}", "  {\n    |\n  }"],
    ["Enter", "  [|", "  [\n    |"],
    ["{", '"a": |', '"a": {|}'],
    ["[", "|a|", "[|a|]"],
    ['"', "{|}", '{"|"}'],
    ['"', '{"a|"}', '{"a"|}'],
    ['"', '{"a\\|"}', undefined],
    ["{", '"a|"', undefined],
    ["{", "|abc", undefined],
    ["}", "{|}", "{}|"],
    ["Backspace", "a{|}b", "a|b"],
    ["Backspace", "a|b", undefined],
    ["x", "|", undefined],
  ])("%s on %j gives %j", (key, before, after) => {
    expect(press(before, key)).toBe(after);
  });

  it("splits tokens at line breaks and keeps empty lines", () => {
    expect(
      tokenLines([
        { text: "<!-- a\n\nb -->", cls: "quiet" },
        { text: "x", cls: "" },
      ]),
    ).toEqual([
      [{ text: "<!-- a", cls: "quiet" }],
      [],
      [
        { text: "b -->", cls: "quiet" },
        { text: "x", cls: "" },
      ],
    ]);
  });
});

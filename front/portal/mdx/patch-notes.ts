// Reads docs/patch-notes/<product>.md, whose format tools/patch-notes.py checks.

export type NoteType = "new" | "improved" | "fixed" | "breaking";
export type NoteAudience = "users" | "developers";

export interface PatchNote {
  /** The product's id: its file name. */
  product: string;
  /** Unique within the product, for its address. */
  slug: string;
  title: string;
  /** YYYY-MM-DD, the day of the release in Brazil. */
  date: string;
  /** The release it's about, `identityx-ui/v0.16.0`. */
  tag: string;
  type: NoteType;
  audience: NoteAudience[];
  /** The first paragraph, as plain text. */
  summary: string;
  /** The Markdown under the fields. */
  body: string;
}

/** A note without its body, for lists. */
export type NoteHead = Omit<PatchNote, "body">;

const FENCE = /^(```|~~~)/;

/** A file's text cut at its `## ` headings, minus the ones inside code blocks. */
function sections(text: string): string[][] {
  const found: string[][] = [];
  let fenced = false;
  for (const line of text.split(/\r?\n/)) {
    if (FENCE.test(line)) fenced = !fenced;
    if (!fenced && line.startsWith("## ")) found.push([line]);
    else found.at(-1)?.push(line);
  }
  return found;
}

/** The first paragraph with words in it, or the first item when the note opens with a list. */
function firstWords(body: string): string {
  const paragraph = body.split(/\n\s*\n/).find((part) => plain(part) && !part.startsWith("#")) ?? "";
  const item = /^[-*] ([\s\S]*?)(?=\n[-*] |$)/.exec(paragraph);
  return plain(item ? item[1] : paragraph);
}

const plain = (markdown: string) =>
  markdown
    .replace(/!\[[^\]]*\]\([^)]*\)/g, "")
    .replace(/\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/[*`]/g, "")
    .replace(/\s+/g, " ")
    .trim();

/** One product's notes, in the file's order: newest first. */
export function parsePatchNotes(product: string, text: string): PatchNote[] {
  const seen = new Map<string, number>();
  return sections(text).map(([heading, ...lines]) => {
    const title = heading.slice(3).trim();
    const field = (name: string) =>
      lines.map((line) => new RegExp(`^- \\*\\*${name}:\\*\\*\\s*(.+)$`).exec(line)?.[1].trim()).find(Boolean) ?? "";
    const lastField = lines.findLastIndex((line) => /^- \*\*(Date|Tag|Type|For):\*\*/.test(line));
    const body = lines.slice(lastField + 1).join("\n").trim();
    const base = title.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");
    const count = (seen.get(base) ?? 0) + 1;
    seen.set(base, count);
    return {
      product,
      slug: count === 1 ? base : `${base}-${count}`,
      title,
      date: field("Date"),
      tag: field("Tag"),
      type: field("Type") as NoteType,
      audience: field("For").split(",").map((word) => word.trim()).filter(Boolean) as NoteAudience[],
      summary: firstWords(body),
      body,
    };
  });
}

import { KINDS, wordsOf, type Entry, type EntryKind, type SearchIndex } from "./entries";

// What was typed, as a tree: the words it can become, then the things under
// each word, then what each of those leads to. Only the open path is ever
// worked out.

export interface TrieNode {
  /** Unique among its siblings. */
  id: string;
  label: string;
  /** How many letters of the label were typed. */
  typed?: number;
  /** How many things are under it. */
  count?: number;
  /** The thing itself, when it's one. */
  entry?: Entry;
  /** The best thing under it, to show before one is picked. */
  first?: Entry;
  /** On a "more" node: the page it goes to. */
  page?: number;
  kids: () => TrieNode[];
}

/** A level lists this many before it needs a "more". */
const PER = 7;

const lazy = <T>(make: () => T): (() => T) => {
  let made: { value: T } | undefined;
  return () => (made ??= { value: make() }).value;
};

function leaf(index: SearchIndex, entry: Entry): TrieNode {
  return { id: entry.id, label: entry.label, entry, kids: lazy(() => grouped(index, index.related(entry))) };
}

/** A short list as it is; a long one of different kinds by kind first. */
function grouped(index: SearchIndex, entries: readonly Entry[]): TrieNode[] {
  const kinds = (Object.keys(KINDS) as EntryKind[]).filter((kind) => entries.some((entry) => entry.kind === kind));
  if (entries.length <= PER || kinds.length < 2) return entries.map((entry) => leaf(index, entry));
  return kinds.map((kind) => {
    const mine = entries.filter((entry) => entry.kind === kind);
    return { id: `kind:${kind}`, label: KINDS[kind], count: mine.length, first: mine[0], kids: lazy(() => mine.map((entry) => leaf(index, entry))) };
  });
}

/**
 * The tree for what was typed. Every word but the last has to match; the last
 * one is still being typed, so it opens into the words it can become. Null
 * when nothing matches.
 */
export function search(index: SearchIndex, query: string): TrieNode | null {
  const typed = wordsOf(query);
  const last = typed.pop();
  if (!last) return null;
  const starts = (words: readonly string[], prefix: string) => words.some((word) => word.startsWith(prefix));
  const matching = index.entries.filter((entry) => typed.every((word) => starts(entry.words, word) || starts(entry.also, word)));

  const byWord = new Map<string, Entry[]>();
  for (const entry of matching) {
    let words = [...new Set(entry.words.filter((word) => word.startsWith(last)))];
    if (words.length === 0) words = entry.also.filter((word) => word.startsWith(last)).slice(0, 1);
    for (const word of words) byWord.set(word, [...(byWord.get(word) ?? []), entry]);
  }
  if (byWord.size === 0) return null;

  // Things whose name starts with it first, then the shorter names.
  const leads = (entry: Entry) => (wordsOf(entry.label)[0]?.startsWith(last) ? 0 : 1);
  const words = [...byWord]
    .sort(([a, x], [b, y]) => Number(b === last) - Number(a === last) || y.length - x.length || a.length - b.length)
    .map(([word, found]): TrieNode => {
      const entries = found.sort((a, b) => leads(a) - leads(b) || a.label.length - b.label.length);
      return { id: `word:${word}`, label: word, typed: last.length, count: entries.length, first: entries[0], kids: lazy(() => grouped(index, entries)) };
    });
  const [only] = words;
  if (words.length === 1) return { ...only, typed: undefined };
  return { id: "", label: last, first: only.first, kids: () => words };
}

/** What one level shows: a page of it, and a way to the next. */
export function pageOf(node: TrieNode, from = 0): TrieNode[] {
  const all = node.kids();
  if (all.length <= PER + 1) return all;
  const rest = all.length - from - PER;
  return [
    ...all.slice(from, from + PER),
    { id: "more", label: rest > 0 ? `${rest} more` : "Back to the first", page: rest > 0 ? from + PER : 0, kids: () => [] },
  ];
}

/** Which page each opened level is on, by the path to it. */
export type Pages = Readonly<Record<string, number>>;
export const pathKey = (path: readonly string[]): string => path.join("\n");

/** The levels on screen: the root's, then one for every step of the path. */
export function levelsOf(root: TrieNode, path: readonly string[], pages: Pages): { node: TrieNode; kids: TrieNode[] }[] {
  const levels: { node: TrieNode; kids: TrieNode[] }[] = [];
  let node: TrieNode | undefined = root;
  for (let depth = 0; node; depth++) {
    const kids = pageOf(node, pages[pathKey(path.slice(0, depth))]);
    levels.push({ node, kids });
    node = kids.find((kid) => kid.id === path[depth]);
  }
  return levels;
}

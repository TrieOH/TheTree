import type { TrieNode } from "./trie";

// Where the tree's words go: every level is a column, evenly spaced and
// centered on the word that opened it.

export const ROW = 50;
const GAP = 46;
const LEAF = 212;
const LEFT = 20;

export interface Placed {
  key: string;
  depth: number;
  at: number;
  node: TrieNode;
  x: number;
  y: number;
  width: number;
  /** The line from its parent. */
  path: string;
}

export interface Drawing {
  root: { label: string; x: number; width: number };
  nodes: Placed[];
  /** The middle of the last column, and its right edge. */
  focus: { y: number; right: number };
}

/** Measures text; the caller knows the fonts. */
export type Measure = (text: string, role: "root" | "word" | "more" | "count") => number;

export function widthOf(node: TrieNode, measure: Measure): number {
  if (node.entry) return LEAF;
  if (node.page !== undefined) return measure(node.label, "more") + 20;
  return measure(node.label, "word") + 18 + (node.count ? measure(String(node.count), "count") + 6 : 0);
}

export function draw(levels: readonly { node: TrieNode; kids: readonly TrieNode[] }[], path: readonly string[], measure: Measure): Drawing {
  const label = levels[0].node.label;
  const root = { label, x: LEFT, width: measure(label, "root") + 4 };
  const nodes: Placed[] = [];
  let from = { x: root.x, y: 0, width: root.width };
  let focus = { y: 0, right: root.x + root.width };
  levels.forEach(({ kids }, depth) => {
    if (kids.length === 0) return;
    const x = from.x + from.width + GAP;
    const start = from.x + from.width + 4;
    const parent = from;
    focus = { y: parent.y, right: x + Math.max(...kids.map((kid) => widthOf(kid, measure))) };
    kids.forEach((node, at) => {
      const y = parent.y + (at - (kids.length - 1) / 2) * ROW;
      const width = widthOf(node, measure);
      const curve = `M${start} ${parent.y}C${start + GAP / 2} ${parent.y},${x - GAP / 2} ${y},${x - 2} ${y}`;
      nodes.push({ key: [...path.slice(0, depth), node.id].join("\n"), depth, at, node, x, y, width, path: curve });
      if (path[depth] === node.id) from = { x, y, width };
    });
  });
  return { root, nodes, focus };
}

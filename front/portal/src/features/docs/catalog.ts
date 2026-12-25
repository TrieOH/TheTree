import type { Component } from "solid-js";
import type { DocMeta } from "./types";

// Docs come straight from the repo's docs/ folder at build time; nothing is
// copied into the portal. Decisions are the ADRs; the other categories fill
// in as reports and runbooks are converted (phase 4).

export type DocCategoryId = "decisions" | "runbooks" | "incident-reports" | "onboarding" | "backend";

export interface DocCategory {
  id: DocCategoryId;
  label: string;
  description: string;
}

// Backend docs and runbooks are listed together with each service's docs, as
// Guides (./guides.ts); the others have a page of their own.
export const DOC_CATEGORIES: readonly DocCategory[] = [
  { id: "onboarding", label: "Onboarding", description: "Read them in order. You will have the apps running by the third." },
  { id: "decisions", label: "Decisions", description: "A line joins a decision to the one it replaced." },
  { id: "incident-reports", label: "Incidents", description: "And what changed after." },
  { id: "backend", label: "Backend guide", description: "How our Go APIs are built, from the first line to adding a feature." },
  { id: "runbooks", label: "Runbook", description: "How to deploy, roll back and fix the usual things." },
];

type Loader = () => Promise<{ default: Component<{ components?: Record<string, unknown> }> }>;

export interface DocEntry {
  category: DocCategoryId;
  slug: string;
  meta: DocMeta;
  /** Its path in the repo. */
  file: string;
  load: Loader;
}

const adrMeta = import.meta.glob<DocMeta>("../../../../../docs/adr/*.md", {
  eager: true,
  import: "meta",
});
const adrContent = import.meta.glob<Awaited<ReturnType<Loader>>>("../../../../../docs/adr/*.md");

/** `../../docs/adr/ADR-0001.md` → `docs/adr/ADR-0001.md` */
export const repoPath = (path: string): string => path.replace(/^(\.\.\/)+/, "");

function slugOf(path: string): string {
  return path.slice(path.lastIndexOf("/") + 1).replace(/\.mdx?$/, "").toLowerCase();
}

const decisions: DocEntry[] = Object.entries(adrMeta)
  .map(([path, meta]) => ({
    category: "decisions" as const,
    slug: slugOf(path),
    meta,
    file: repoPath(path),
    load: adrContent[path] as Loader,
  }))
  // Newest decision first.
  .sort((a, b) => b.slug.localeCompare(a.slug));

// Written docs: docs/<folder>/*.md(x), titled by their `# Heading`.
const guideMeta = import.meta.glob<DocMeta>("../../../../../docs/{onboarding,backend,runbooks,incidents}/*.{md,mdx}", {
  eager: true,
  import: "meta",
});
const guideContent = import.meta.glob<Awaited<ReturnType<Loader>>>(
  "../../../../../docs/{onboarding,backend,runbooks,incidents}/*.{md,mdx}",
);
const FOLDER: Record<string, DocCategoryId> = {
  onboarding: "onboarding",
  backend: "backend",
  runbooks: "runbooks",
  incidents: "incident-reports",
};

function guides(category: DocCategoryId): DocEntry[] {
  return Object.entries(guideMeta)
    .filter(([path]) => FOLDER[path.split("/").at(-2)!] === category)
    .map(([path, meta]) => ({ category, slug: slugOf(path), meta, file: repoPath(path), load: guideContent[path] as Loader }))
    .sort((a, b) => rank(a) - rank(b) || (a.meta.title ?? a.slug).localeCompare(b.meta.title ?? b.slug));
}

function rank(doc: DocEntry): number {
  const order = Number(doc.meta.order);
  return Number.isFinite(order) && doc.meta.order ? order : Infinity;
}

const DOCS: Record<DocCategoryId, readonly DocEntry[]> = {
  decisions,
  runbooks: guides("runbooks"),
  // Newest incident first; their files are named by date.
  "incident-reports": guides("incident-reports").toSorted((a, b) => b.slug.localeCompare(a.slug)),
  onboarding: guides("onboarding"),
  backend: guides("backend"),
};

export function findCategory(id: string): DocCategory | undefined {
  return DOC_CATEGORIES.find((category) => category.id === id);
}

export function docsIn(category: DocCategoryId): readonly DocEntry[] {
  return DOCS[category];
}

export function findDoc(category: string, slug: string): DocEntry | undefined {
  const known = findCategory(category);
  return known ? DOCS[known.id].find((doc) => doc.slug === slug) : undefined;
}

/** A doc without its loader: safe to hand through route loader data. */
export type DocLink = Pick<DocEntry, "category" | "slug" | "meta" | "file">;

/** The docs on either side of one, in the category's listed order. */
export function neighboursOf(doc: DocEntry): { previous?: DocLink; next?: DocLink } {
  const docs = DOCS[doc.category];
  const at = docs.findIndex((other) => other.slug === doc.slug);
  const link = (entry?: DocEntry): DocLink | undefined =>
    entry && { category: entry.category, slug: entry.slug, meta: entry.meta, file: entry.file };
  return at < 0 ? {} : { previous: link(docs[at - 1]), next: link(docs[at + 1]) };
}

/** An ADR by its number ("ADR-0011"), loader stripped. */
export function decisionByNumber(number: string): DocLink | undefined {
  const doc = decisions.find((entry) => entry.meta.number === number);
  return doc && { category: doc.category, slug: doc.slug, meta: doc.meta, file: doc.file };
}

/** "accepted; `repo/` amended …" → "accepted" */
export function statusWord(status: string | undefined): string | undefined {
  return status?.match(/^[a-z]+/i)?.[0].toLowerCase();
}

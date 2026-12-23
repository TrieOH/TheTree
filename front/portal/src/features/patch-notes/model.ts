import type { Component } from "solid-js";
import notes from "virtual:patch-notes";
import { SHARED_COLOR } from "@/features/catalog/services";
import { REPO } from "@/features/delivery/model";
import { versionOf } from "@/features/delivery/releases";
import { LANES, isSite } from "@/features/delivery/shipping";
import type { NoteAudience, NoteHead, NoteType } from "../../../mdx/patch-notes";

export type { NoteAudience, NoteType };

export interface Note extends NoteHead {
  load: () => Promise<{ default: Component<{ components?: Record<string, unknown> }> }>;
}

/** A note without its loader: safe to hand through route loader data. */
export type NoteLink = Omit<Note, "load">;

/** Every patch note, newest first. */
export const NOTES: readonly Note[] = notes;

/** The notes written about one release. */
export const notesFor = (tag: string): readonly Note[] => NOTES.filter((note) => note.tag === tag);

export const findNote = (product: string, slug: string): Note | undefined =>
  NOTES.find((note) => note.product === product && note.slug === slug);

// The portal ships and has notes like the products, so it is one of the lanes.
/** Shipping shows what we deploy. A command is only its tag, so it opens on GitHub. */
export const releaseTarget = (note: NoteLink) =>
  note.tag.startsWith("cli/") ? { href: `https://github.com/${REPO}/tree/${note.tag}` } : { to: "/shipping", search: { release: note.tag } };

export const productName = (id: string) => LANES.find((lane) => lane.id === id)?.name ?? id;
export const productColor = (id: string) => LANES.find((lane) => lane.id === id)?.color ?? SHARED_COLOR;

/** The products that have notes. */
export const NOTE_PRODUCTS: readonly string[] = [...new Set(NOTES.map((note) => note.product))].sort((a, b) =>
  productName(a).localeCompare(productName(b)),
);

/** `website v0.16.0`, `CLI v1.0.0`, or just the version for an API. */
export const noteVersion = (note: NoteLink): string => {
  const component = note.tag.slice(0, note.tag.lastIndexOf("/"));
  return `${component.startsWith("cli/") ? "CLI " : isSite(component) ? "website " : ""}${versionOf(note.tag)}`;
};

export const NOTE_TYPES: Record<NoteType, { label: string; color: string }> = {
  new: { label: "New", color: "var(--ok)" },
  improved: { label: "Improved", color: "var(--svc-univents)" },
  fixed: { label: "Fixed", color: "var(--warn)" },
  breaking: { label: "Breaking", color: "var(--bad)" },
};

export interface NoteFilter {
  product?: string;
  type?: NoteType;
  audience?: NoteAudience;
}

export const filterNotes = <T extends NoteLink>(all: readonly T[], filter: NoteFilter): T[] =>
  all.filter(
    (note) =>
      (!filter.product || note.product === filter.product) &&
      (!filter.type || note.type === filter.type) &&
      (!filter.audience || note.audience.includes(filter.audience)),
  );

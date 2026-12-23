import notes from "virtual:patch-notes";
import { REPO } from "@/features/delivery/model";
import type { NoteHead } from "../../../mdx/patch-notes";

export type Note = NoteHead;

/** Every patch note, newest first. */
export const NOTES: readonly Note[] = notes;

/** The notes written about one release. */
export const notesFor = (tag: string): readonly Note[] => NOTES.filter((note) => note.tag === tag);

export const noteUrl = (note: Note) => `https://github.com/${REPO}/blob/main/docs/patch-notes/${note.product}.md`;

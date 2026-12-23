import { readFileSync, readdirSync } from "node:fs";
import { fileURLToPath } from "node:url";
import type { Plugin } from "vite";
import { parsePatchNotes } from "./patch-notes.ts";

// `virtual:patch-notes`: every note in docs/patch-notes, read at build time,
// without its body so a list of them stays small.

const ID = "virtual:patch-notes";
const RESOLVED = `\0${ID}`;
const DIR = fileURLToPath(new URL("../../../docs/patch-notes/", import.meta.url));

export function patchNotes(): Plugin {
  return {
    name: "portal:patch-notes",
    resolveId: (id) => (id === ID ? RESOLVED : undefined),
    load(id) {
      if (id !== RESOLVED) return undefined;
      const files = readdirSync(DIR).filter((file) => file.endsWith(".md") && file !== "README.md");
      const notes = files.flatMap((file) => {
        this.addWatchFile(DIR + file);
        return parsePatchNotes(file.replace(/\.md$/, ""), readFileSync(DIR + file, "utf8"));
      });
      notes.sort((a, b) => b.date.localeCompare(a.date));
      return `export default ${JSON.stringify(notes.map((note) => ({ ...note, body: undefined })))};`;
    },
  };
}

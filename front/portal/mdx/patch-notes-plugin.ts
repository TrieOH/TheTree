import { readFileSync, readdirSync } from "node:fs";
import { fileURLToPath } from "node:url";
import type { Plugin } from "vite";
import { parsePatchNotes, type PatchNote } from "./patch-notes.ts";

// `virtual:patch-notes`: every note in docs/patch-notes, read at build time.
// The list carries what a list shows; a note's text is its own small module,
// `docs/patch-notes/<product>.md?note=<slug>`, that goes through the same
// Markdown pipeline as every doc.

const ID = "virtual:patch-notes";
const RESOLVED = `\0${ID}`;
const DIR = fileURLToPath(new URL("../../../docs/patch-notes/", import.meta.url));
const NOTE = /\/docs\/patch-notes\/([\w-]+)\.md\?note=([\w-]+)$/;

const read = (product: string): PatchNote[] => parsePatchNotes(product, readFileSync(`${DIR}${product}.md`, "utf8"));

export function patchNotes(): Plugin {
  return {
    name: "portal:patch-notes",
    // Before the Markdown plugin, which compiles what `load` gives.
    enforce: "pre",
    resolveId(id) {
      if (id === ID) return RESOLVED;
      // Always the real path: Vite may ask with its own prefix, and the note's
      // pictures are found from here.
      const [, product, slug] = NOTE.exec(id) ?? [];
      return product ? `${DIR}${product}.md?note=${slug}` : undefined;
    },
    load(id) {
      const [, product, slug] = NOTE.exec(id) ?? [];
      if (product) {
        this.addWatchFile(`${DIR}${product}.md`);
        return read(product).find((note) => note.slug === slug)?.body ?? "";
      }
      if (id !== RESOLVED) return undefined;
      const products = readdirSync(DIR).flatMap((file) => (file.endsWith(".md") && file !== "README.md" ? [file.slice(0, -3)] : []));
      for (const name of products) this.addWatchFile(`${DIR}${name}.md`);
      const notes = products.flatMap(read).sort((a, b) => b.date.localeCompare(a.date));
      const rows = notes.map((note) => {
        const head = JSON.stringify({ ...note, body: undefined });
        return `{...${head}, load: () => import(${JSON.stringify(`${DIR}${note.product}.md?note=${note.slug}`)})}`;
      });
      return `export default [${rows.join(",\n")}];`;
    },
  };
}

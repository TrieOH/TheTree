import { render } from "@solidjs/testing-library";
import { describe, expect, it } from "vitest";
import { docsIn } from "@/features/docs/catalog";
import { docComponents } from "@/features/docs/components";
import { guideSets, pageCount, unwritten } from "@/features/docs/guides";
import { serviceDocs } from "@/features/docs/service-docs";
import { NOTES, NOTE_PRODUCTS, NOTE_TYPES, filterNotes, findNote, noteVersion, productName, releaseTarget } from "@/features/patch-notes/model";
import { SERVICES } from "@/features/catalog/services";

describe("guides", () => {
  it("lists every backend doc, runbook and service doc exactly once", () => {
    const pages = guideSets().flatMap((set) => set.groups.flatMap((group) => group.pages.map((page) => page.href)));
    const written = docsIn("backend").length + docsIn("runbooks").length + SERVICES.reduce((n, s) => n + serviceDocs(s.id).length, 0);
    expect(new Set(pages).size).toBe(pages.length);
    expect(pages).toHaveLength(written);
    for (const set of guideSets()) expect(pageCount(set)).toBeGreaterThan(0);
  });

  it("names only the services nobody has written about", () => {
    for (const service of SERVICES) {
      expect(unwritten()?.includes(service.name) ?? false).toBe(serviceDocs(service.id).length === 0);
    }
  });
});

describe("patch notes", () => {
  it("filters by product, kind and reader together", () => {
    const note = NOTES[0];
    const found = filterNotes(NOTES, { product: note.product, type: note.type, audience: note.audience[0] });
    expect(found).toContain(note);
    expect(found.every((n) => n.product === note.product && n.type === note.type)).toBe(true);
    expect(filterNotes(NOTES, {})).toHaveLength(NOTES.length);
  });

  it("includes the portal's own, by name", () => {
    expect(NOTE_PRODUCTS).toContain("portal");
    expect(productName("portal")).toBe("Portal");
    expect(noteVersion(NOTES.find((note) => note.tag === "portal-ui/v0.21.0")!)).toBe("v0.21.0");
  });

  it("tells a command's release from its server's, and opens it where it exists", () => {
    const cli = NOTES.find((note) => note.tag === "cli/go/wspr/v1.0.0")!;
    expect([productName(cli.product), noteVersion(cli)]).toEqual(["WSPR", "CLI v1.0.0"]);
    expect(releaseTarget(cli)).toEqual({ href: "https://github.com/TrieOH/TheTree/tree/cli/go/wspr/v1.0.0" });
    expect(releaseTarget(NOTES.find((note) => note.product === "portal")!)).toMatchObject({ to: "/shipping" });
  });

  it("knows every kind of note", () => {
    for (const note of NOTES) expect(NOTE_TYPES[note.type]).toBeDefined();
  });

  // Slow once: on a clean checkout this is what compiles every note.
  it("renders every note's text, with its pictures bundled", async () => {
    for (const note of NOTES) {
      expect(findNote(note.product, note.slug)).toBe(note);
      const { default: Content } = await note.load();
      const { container } = render(() => <Content components={docComponents} />);
      expect(container.textContent!.trim()).not.toBe("");
      expect(container.textContent).not.toContain("Tag:");
      for (const picture of container.querySelectorAll("img")) {
        expect(picture.getAttribute("src")).not.toMatch(/^\.\./);
        expect(picture.getAttribute("alt")).not.toBe("");
      }
    }
  }, 30_000);
});

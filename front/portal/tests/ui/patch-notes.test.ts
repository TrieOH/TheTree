import { describe, expect, it } from "vitest";
import { NOTES, notesFor } from "@/features/patch-notes/model";
import { parsePatchNotes } from "../../mdx/patch-notes";

const FILE = `# Payssage

Not a note.

## Safer refunds

- **Date:** 2026-12-22
- **Tag:** payssage/v0.26.0
- **Type:** fixed
- **For:** users, developers

![A picture](../../assets/x.webp)

A refund with **no** [reason](https://example.com) works
again.

### How

\`\`\`md
## Not a note either
\`\`\`

## Safer refunds

- **Date:** 2026-12-01
- **Tag:** payssage-ui/v0.5.0
- **Type:** new
- **For:** users

- **First** thing,
  on two lines
- Second thing
`;

describe("parsePatchNotes", () => {
  const notes = parsePatchNotes("payssage", FILE);

  it("reads the fields and skips headings inside code", () => {
    expect(notes).toHaveLength(2);
    expect(notes[0]).toMatchObject({
      product: "payssage",
      title: "Safer refunds",
      date: "2026-12-22",
      tag: "payssage/v0.26.0",
      type: "fixed",
      audience: ["users", "developers"],
      summary: "A refund with no reason works again.",
    });
    expect(notes[0].body).toContain("## Not a note either");
    expect(notes[0].body).not.toContain("**Date:**");
  });

  it("sums a list up by its first item", () => {
    expect(notes[1].summary).toBe("First thing, on two lines");
  });

  it("gives notes with one title different addresses", () => {
    expect(notes.map((n) => n.slug)).toEqual(["safer-refunds", "safer-refunds-2"]);
  });
});

describe("the repo's notes", () => {
  it("are all complete, newest first", () => {
    expect(NOTES.length).toBeGreaterThan(0);
    for (const note of NOTES) {
      expect(note.date).toMatch(/^\d{4}-\d\d-\d\d$/);
      expect(note.summary).not.toBe("");
      expect(notesFor(note.tag)).toContain(note);
    }
    expect(NOTES.map((n) => n.date)).toEqual(NOTES.map((n) => n.date).toSorted().reverse());
  });
});

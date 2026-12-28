import { describe, expect, it } from "vitest";
import {
  ACTION_LINK,
  EMAIL_KIND_META,
  fillTemplate,
  renderEmailPreview,
  starterTemplate,
} from "@/features/emails/model";
import { tokenizeHtml } from "@/features/emails/model/tokenize-html";

// What `emails.Data` offers in api/identityx/internal/features/emails/emails.go.
const API_VARIABLES = [
  "ActionURL",
  "ProjectName",
  "Expiry",
  "ProjectDomain",
  "Email",
  "TosVersion",
  "EffectiveDate",
  "TosContent",
];
const used = (text: string) =>
  [...text.matchAll(/\{\{\s*\.(\w+)\s*\}\}/g)].map((match) => match[1]);

describe("email templates", () => {
  it.each(["verify", "reset", "tos"] as const)(
    "%s only offers and writes variables the API knows",
    (kind) => {
      const meta = EMAIL_KIND_META[kind];
      const starter = starterTemplate(kind);
      for (const name of [
        ...meta.variables.map((variable) => variable.name),
        ...used(starter),
      ])
        expect(API_VARIABLES).toContain(name);
      if (meta.needsLink) expect(starter).toContain(ACTION_LINK);
    },
  );

  it("fills variables and conditions like the API", () => {
    const text =
      "Hello{{if .Email}} {{.Email}}{{end}}, {{if .TosVersion}}terms{{else}}{{if .ProjectName}}{{ .ProjectName }}{{end}}{{end}}. {{.Unknown}}";
    expect(fillTemplate(text, "verify", { ProjectName: "Acme" })).toBe(
      "Hello user@example.com, Acme. {{.Unknown}}",
    );
  });

  it("shows plain text as text", () => {
    expect(renderEmailPreview("1 < 2 & {{.Expiry}}", "reset")).toContain(
      "1 &lt; 2 &amp; 10",
    );
  });

  it("colours the text without losing any of it", () => {
    const text = `<!doctype html>\n<a href="{{.ActionURL}}" class='x' hidden>Hi {{.Email}}</a>\n<!-- a > b --><br/>\n<p style="unfinished`;
    const tokens = tokenizeHtml(text);
    expect(tokens.map((token) => token.text).join("")).toBe(text);
    expect(
      tokens
        .filter((token) => token.cls.includes("text-accent"))
        .map((token) => token.text),
    ).toEqual(["{{.ActionURL}}", "{{.Email}}"]);
  });
});

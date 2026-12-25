import { cleanup, fireEvent, render, screen } from "@solidjs/testing-library";
import { createSignal } from "solid-js";
import { afterEach, describe, expect, it } from "vitest";
import {
  fieldsFromJsonSchema,
  jsonSchemaFromFields,
} from "@/features/profiles/model/schema-builder";
import { parseSchemaJson } from "@/features/profiles/model/schema-json";
import { tokenizeJson } from "@/features/profiles/model/tokenize-json";
import { JsonEditor } from "@/features/profiles/ui/JsonEditor";

afterEach(cleanup);

const schema = {
  $schema: "https://json-schema.org/draft/2020-12/schema",
  type: "object",
  additionalProperties: false,
  properties: {
    name: { type: "string", title: "Name", minLength: 2 },
    year: { type: "integer", minimum: 1900 },
    level: { enum: [1, 2, 3] },
    tags: { type: "array", items: { type: "string" } },
  },
  required: ["name"],
};

describe("builder and JSON", () => {
  it("keeps the rules the builder doesn't show", () => {
    expect(jsonSchemaFromFields(fieldsFromJsonSchema(schema), schema)).toEqual(
      schema,
    );
  });

  it("writes only what changed in the builder", () => {
    const fields = fieldsFromJsonSchema(schema);
    const [name, year, level] = fields;
    const next = jsonSchemaFromFields(
      [
        { ...name, description: "Shown in the app", required: false },
        { ...year, type: "boolean" },
        { ...level, options: "low, high" },
      ],
      schema,
    );
    expect(next).toEqual({
      $schema: schema.$schema,
      type: "object",
      additionalProperties: false,
      properties: {
        name: { ...schema.properties.name, description: "Shown in the app" },
        year: { type: "boolean", minimum: 1900 },
        level: { enum: ["low", "high"] },
      },
    });
  });
});

describe("explaining broken JSON", () => {
  it.each([
    ['{\n  "a": 1\n  "b": 2\n}', 2, "A comma is missing after this."],
    ['{\n  "a": 1,\n}', 2, "Remove the comma before }."],
    ["{\n  a: 1\n}", 2, "Property names need double quotes."],
    ['{\n  "a" 1\n}', 2, "A colon is missing after this name."],
    ['{\n  "a": text\n}', 2, "Text values need double quotes."],
    ["{\n  \"a\": 'b'\n}", 2, "Use double quotes instead of single ones."],
    ['{\n  "a": "b\n}', 2, "This text has no closing quote."],
    ['{\n  "a": "\\x"\n}', 2, "This text has a character JSON does not accept."],
    ['{\n  "a":\n}', 3, "A value is missing here."],
    ['{\n  "a": [1, 2\n}', 2, "A comma is missing after this."],
    ['{\n  "a": 1\n', 2, "A closing } is missing."],
    ['{\n  // a\n  "a": 1\n}', 2, "JSON has no comments. Remove this one."],
    ["{}\n{}", 2, "Remove what comes after the schema."],
    ["", 1, "The schema is empty."],
    ["[]", 1, "A schema must start with { and end with }."],
  ])("%j", (text, line, message) => {
    expect(parseSchemaJson(text)).toMatchObject({
      valid: false,
      line,
      message,
    });
  });

  it("colours the text without losing any of it", () => {
    const text = '{ "a" : [1, true, null, "x\\"y"], oops';
    const tokens = tokenizeJson(text);
    expect(tokens.map((token) => token.text).join("")).toBe(text);
  });
});

describe("JSON editor", () => {
  function setup(initial: string) {
    const [value, setValue] = createSignal(initial);
    render(() => <JsonEditor value={value()} onInput={setValue} />);
    return {
      value,
      area: screen.getByRole<HTMLTextAreaElement>("textbox", {
        name: "Profile schema in JSON",
      }),
    };
  }

  it("says which line is wrong and goes there", async () => {
    const { area } = setup('{\n  "a": 1\n  "b": 2\n}');
    fireEvent.click(await screen.findByTitle("Go to this line"));
    expect(document.activeElement).toBe(area);
    expect(area.selectionStart).toBe('{\n  "a": 1'.length);
  });

  it("formats, and has nothing to format after that", async () => {
    const { value, area } = setup('{"a":1}');
    const format = screen.getByRole<HTMLButtonElement>("button", {
      name: "Format",
    });
    fireEvent.click(format);
    expect(area.value).toBe('{\n  "a": 1\n}');
    await Promise.resolve();
    expect(value()).toBe(area.value);
    expect(format.disabled).toBe(true);
  });

  it("lets the keyboard out after Escape", () => {
    const { area } = setup("{}");
    area.focus();
    // `fireEvent` is false when the editor took the key for itself.
    expect(fireEvent.keyDown(area, { key: "Tab" })).toBe(false);
    fireEvent.keyDown(area, { key: "Escape" });
    expect(fireEvent.keyDown(area, { key: "Tab" })).toBe(true);
  });
});

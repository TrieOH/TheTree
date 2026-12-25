import { Match } from "effect";

const fieldType = Match.type<unknown>().pipe(
  Match.whenOr("number", "integer", () => "number" as const),
  Match.when("boolean", () => "boolean" as const),
  Match.when("string", () => "string" as const),
  Match.orElse(() => "other" as const),
);
/** `other` is what only the JSON editor can describe, like lists and objects. */
export type SchemaFieldType =
  | "string"
  | "number"
  | "boolean"
  | "enum"
  | "other";

export interface SchemaField {
  id: string;
  key: string;
  title: string;
  type: SchemaFieldType;
  required: boolean;
  description: string;
  options: string;
  /** The property as it was written, with the rules the builder doesn't show. */
  source?: Record<string, unknown>;
}

export const FIELD_TYPE_OPTIONS: readonly {
  value: SchemaFieldType;
  label: string;
}[] = [
  { value: "string", label: "Text" },
  { value: "number", label: "Number" },
  { value: "boolean", label: "Toggle (Yes/No)" },
  { value: "enum", label: "Select (Options)" },
  { value: "other", label: "Defined in JSON" },
];

export const FIELD_PRESETS: readonly Omit<SchemaField, "id">[] = [
  {
    key: "display_name",
    title: "Display name",
    type: "string",
    required: true,
    description: "Public name shown in the app",
    options: "",
  },
  {
    key: "bio",
    title: "Bio",
    type: "string",
    required: false,
    description: "Short user biography",
    options: "",
  },
  {
    key: "phone",
    title: "Phone",
    type: "string",
    required: false,
    description: "Contact phone number",
    options: "",
  },
  {
    key: "company",
    title: "Company",
    type: "string",
    required: false,
    description: "Organization or company name",
    options: "",
  },
  {
    key: "website",
    title: "Website",
    type: "string",
    required: false,
    description: "Personal or company URL",
    options: "",
  },
];

let nextFieldId = 1;
export function createFieldId(): string {
  return `field_${nextFieldId++}`;
}

export function sanitizeFieldKey(value: string): string {
  return value
    .toLowerCase()
    .replace(/[^a-z0-9_]+/g, "_")
    .replace(/^_+|_+$/g, "");
}

export function fieldsFromJsonSchema(
  schema?: Record<string, unknown> | null,
): SchemaField[] {
  if (!schema || typeof schema !== "object") return [];
  const properties = schema.properties;
  if (!properties || typeof properties !== "object") return [];
  const requiredSet = new Set(
    Array.isArray(schema.required)
      ? schema.required.filter(
          (item): item is string => typeof item === "string",
        )
      : [],
  );

  const fields: SchemaField[] = [];
  for (const [key, rawProp] of Object.entries(properties)) {
    if (!rawProp || typeof rawProp !== "object") continue;
    const source = rawProp as Record<string, unknown>;
    fields.push({
      id: createFieldId(),
      key,
      ...readSource(key, source),
      required: requiredSet.has(key),
      source,
    });
  }
  return fields;
}

function readSource(key: string, source: Record<string, unknown>) {
  const options = Array.isArray(source.enum) ? source.enum.map(String) : [];
  return {
    title: typeof source.title === "string" ? source.title : key,
    type: options.length ? ("enum" as const) : fieldType(source.type),
    description:
      typeof source.description === "string" ? source.description : "",
    options: options.join(", "),
  };
}

/**
 * Writes only what was changed in the builder over what was already there, so
 * rules like `minLength` written in JSON are kept.
 */
function fieldToProperty(field: SchemaField): Record<string, unknown> {
  const property = { ...field.source };
  const before = field.source && readSource(field.key, field.source);
  const write = (name: "title" | "description") => {
    const text = field[name].trim();
    if (before && text === before[name].trim()) return;
    if (text) property[name] = text;
    else delete property[name];
  };

  if (field.type !== before?.type && field.type !== "other") {
    property.type = field.type === "enum" ? "string" : field.type;
    delete property.enum;
  }
  write("title");
  write("description");
  if (
    field.type === "enum" &&
    (before?.type !== "enum" || before.options !== field.options)
  ) {
    const values = field.options
      .split(",")
      .map((value) => value.trim())
      .filter(Boolean);
    if (values.length) property.enum = values;
    else delete property.enum;
  }
  return property;
}

/** `base` is the schema being edited: what isn't a field is kept from it. */
export function jsonSchemaFromFields(
  fields: readonly SchemaField[],
  base?: Record<string, unknown> | null,
): Record<string, unknown> {
  const properties: Record<string, Record<string, unknown>> = {};
  const required: string[] = [];

  for (const field of fields) {
    const key = field.key.trim();
    if (!key) continue;
    properties[key] = fieldToProperty(field);
    if (field.required) required.push(key);
  }

  const schema: Record<string, unknown> = {
    ...base,
    type: "object",
    properties,
    required,
  };
  if (!required.length) delete schema.required;
  return schema;
}

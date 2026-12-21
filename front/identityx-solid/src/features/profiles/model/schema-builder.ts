import { Match } from "effect";

const fieldType = Match.type<string>().pipe(
  Match.whenOr("number", "integer", () => "number" as const),
  Match.when("boolean", () => "boolean" as const),
  Match.orElse(() => "string" as const),
);
export type SchemaFieldType = "string" | "number" | "boolean" | "enum";

export interface SchemaField {
  id: string;
  key: string;
  title: string;
  type: SchemaFieldType;
  required: boolean;
  description: string;
  options: string;
}

export const FIELD_TYPE_OPTIONS: readonly {
  value: SchemaFieldType;
  label: string;
}[] = [
  { value: "string", label: "Text" },
  { value: "number", label: "Number" },
  { value: "boolean", label: "Toggle (Yes/No)" },
  { value: "enum", label: "Select (Options)" },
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
    const prop = rawProp as Record<string, unknown>;
    const enumValues = Array.isArray(prop.enum)
      ? prop.enum.map((v) => String(v))
      : [];
    const rawType = typeof prop.type === "string" ? prop.type : "string";
    const type = enumValues.length ? "enum" : fieldType(rawType);

    fields.push({
      id: createFieldId(),
      key,
      title: typeof prop.title === "string" ? prop.title : key,
      type,
      required: requiredSet.has(key),
      description: typeof prop.description === "string" ? prop.description : "",
      options: enumValues.join(", "),
    });
  }
  return fields;
}

export function jsonSchemaFromFields(
  fields: readonly SchemaField[],
): Record<string, unknown> {
  const properties: Record<string, Record<string, unknown>> = {};
  const required: string[] = [];

  for (const field of fields) {
    const key = field.key.trim();
    if (!key) continue;

    const prop: Record<string, unknown> = {
      type: field.type === "enum" ? "string" : field.type,
    };
    if (field.title.trim()) prop.title = field.title.trim();
    if (field.description.trim()) prop.description = field.description.trim();
    if (field.type === "enum") {
      const values = field.options
        .split(",")
        .map((v) => v.trim())
        .filter(Boolean);
      if (values.length > 0) prop.enum = values;
    }

    properties[key] = prop;
    if (field.required) required.push(key);
  }

  return {
    type: "object",
    properties,
    ...(required.length > 0 ? { required } : {}),
  };
}

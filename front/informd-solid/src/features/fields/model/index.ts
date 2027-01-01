import { Schema, createSchema } from "@trieoh/front-core-solid";
import type { RawJSON } from "@/shared/lib/raw-json";

const FieldType = [
  "string",
  "email",
  "int",
  "float",
  "bool",
  "date",
  "time",
  "datetime",
  "select",
  "file",
  "phone",
  "url",
  "long_text",
  "cpf",
  "rating",
  "scale",
  "note",
] as const;
const SelectBehaviour = [
  "checkbox",
  "radio",
  "dropdown-checkbox",
  "dropdown-radio",
] as const;
export type FieldTypeI = (typeof FieldType)[number];
export type SelectBehaviourI = (typeof SelectBehaviour)[number];

const fieldTypeSchema = Schema.Literals(Object.values(FieldType)).annotate({
  message: "Invalid type",
});

/** Schema for creating/updating a select config */
const createFieldSelectConfigSchema = Schema.Struct({
  behaviour: Schema.Literals(Object.values(SelectBehaviour)).annotate({
    message: "Invalid select behaviour",
  }),
  options: Schema.Unknown,
});

const fieldRequestFields = {
  key: Schema.String.annotate({ message: "Field key is required" }),
  title: Schema.String.annotate({ message: "Field title is required" }),
  description: Schema.optional(Schema.NullOr(Schema.String)),
  position_hint: Schema.Number.annotate({
    message: "Position hint must be a number",
  }),
  required: Schema.Boolean.annotate({ message: "Required must be a boolean" }),
  type: fieldTypeSchema,
  placeholder: Schema.optional(Schema.Unknown),
  default_value: Schema.optional(Schema.Unknown),
  config: Schema.optional(Schema.Unknown),
  // Only required when type is "select".
  select_config: Schema.optional(createFieldSelectConfigSchema),
};

export const createFieldRequestSchema = createSchema(
  Schema.Struct(fieldRequestFields),
);

export const fieldUpdateRequestSchema = createSchema(
  Schema.Struct({
    id: Schema.String.annotate({ message: "Field ID is required" }),
    ...fieldRequestFields,
  }),
);

export interface CreateFieldSelectConfigRequestI {
  behaviour: SelectBehaviourI;
  options: RawJSON;
}

export interface CreateFieldRequestI {
  key: string;
  title: string;
  description?: string | null;
  position_hint: number;
  required: boolean;
  type: FieldTypeI;
  placeholder?: RawJSON;
  default_value?: RawJSON;
  config?: RawJSON;
  select_config?: CreateFieldSelectConfigRequestI;
}

export interface FieldUpdateI extends CreateFieldRequestI {
  id: string;
}

export interface FieldI extends CreateFieldRequestI {
  id: string;
  step_id: string;
}

export interface OptionI {
  label: string;
  value: string;
}

export interface FieldSelectConfigI extends CreateFieldSelectConfigRequestI {
  options: (OptionI | string)[];
}

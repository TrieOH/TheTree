import type {
  CreateFieldRequest,
  CreateFieldSelectConfigRequest,
  Field,
  FieldSelectConfig,
  UpdateFieldRequest,
} from "@trieoh/informd-api/schemas";
import { FieldType, SelectBehaviour, SelectValueType } from "@trieoh/informd-api/schemas";
import { Schema, createSchema } from "@trieoh/front-core-solid";
import type { RawJSON } from "@/shared/lib/raw-json";

export type FieldTypeI = FieldType;

export type SelectBehaviourI = SelectBehaviour;

export type SelectValueTypeI = SelectValueType;

const fieldTypeSchema = Schema.Literals(Object.values(FieldType)).annotate({
  message: "Invalid type",
});

/** Schema for creating/updating a select config */
const createFieldSelectConfigSchema = Schema.Struct({
  behaviour: Schema.Literals(Object.values(SelectBehaviour)).annotate({
    message: "Invalid select behaviour",
  }),
  value_type: Schema.Literals(Object.values(SelectValueType)).annotate({
    message: "Invalid select value type",
  }),
  options: Schema.Unknown,
});

const fieldRequestFields = {
  key: Schema.String.annotate({ message: "Field key is required" }),
  title: Schema.String.annotate({ message: "Field title is required" }),
  description: Schema.optional(Schema.NullOr(Schema.String)),
  position_hint: Schema.Number.annotate({ message: "Position hint must be a number" }),
  required: Schema.Boolean.annotate({ message: "Required must be a boolean" }),
  type: fieldTypeSchema,
  placeholder: Schema.optional(Schema.Unknown),
  default_value: Schema.optional(Schema.Unknown),
  config: Schema.optional(Schema.Unknown),
  // Only required when type is "select".
  select_config: Schema.optional(createFieldSelectConfigSchema),
};

export const createFieldRequestSchema = createSchema(Schema.Struct(fieldRequestFields));

export const fieldUpdateRequestSchema = createSchema(
  Schema.Struct({
    id: Schema.String.annotate({ message: "Field ID is required" }),
    ...fieldRequestFields,
  }),
);

type RawFields = "placeholder" | "default_value" | "config";

export interface CreateFieldSelectConfigRequestI
  extends Omit<CreateFieldSelectConfigRequest, "options"> {
  options: RawJSON;
}

export interface CreateFieldRequestI
  extends Omit<CreateFieldRequest, RawFields | "select_config"> {
  placeholder?: RawJSON;
  default_value?: RawJSON;
  config?: RawJSON;
  select_config?: CreateFieldSelectConfigRequestI;
}

export interface FieldUpdateI
  extends Omit<UpdateFieldRequest, RawFields | "select_config"> {
  placeholder?: RawJSON;
  default_value?: RawJSON;
  config?: RawJSON;
  select_config?: CreateFieldSelectConfigRequestI;
}

export interface FieldI extends Omit<Field, "type" | RawFields> {
  type: FieldTypeI;
  placeholder?: RawJSON;
  default_value?: RawJSON;
  config?: RawJSON;
}

export interface OptionI {
  label: string;
  value: string;
}

export interface FieldSelectConfigI
  extends Omit<FieldSelectConfig, "behaviour" | "value_type" | "options"> {
  behaviour: SelectBehaviourI;
  value_type: SelectValueTypeI;
  options: (OptionI | string)[];
}

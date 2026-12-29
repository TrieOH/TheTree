import {
  createSchema,
  maxLength,
  minLength,
  Schema,
} from "@trieoh/front-core-solid/effect-schema";

export const groupSearch = createSchema(
  Schema.Struct({ group: Schema.optional(Schema.String) }),
);
const text = Schema.Trim.pipe(minLength(1), maxLength(200));
export const groupInput = createSchema(
  Schema.Struct({ id: text, label: text }),
);

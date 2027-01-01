import { createSchema, Schema } from "@trieoh/front-core-solid/effect-schema";

export const groupSearch = createSchema(
  Schema.Struct({ group: Schema.optional(Schema.String) }),
);

import { createSchema, Schema } from "@trieoh/front-core-solid/effect-schema";

export const authTokenSearchSchema = createSchema(
  Schema.Struct({
    token: Schema.optional(Schema.String),
  }),
);

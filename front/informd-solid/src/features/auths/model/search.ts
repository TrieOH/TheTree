import { Schema, createSchema } from "@trieoh/front-core-solid";

export const authTokenSearchSchema = createSchema(
  Schema.Struct({ token: Schema.optional(Schema.String) }),
);

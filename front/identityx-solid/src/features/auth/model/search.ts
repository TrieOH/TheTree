import { createSchema, Schema } from "@/shared/lib/effect-schema";

export const authTokenSearchSchema = createSchema(
  Schema.Struct({
    token: Schema.optional(Schema.String),
  }),
);

import { createSchema, Schema } from "@trieoh/front-core-solid/effect-schema";

export const authTokenSearchSchema = createSchema(
  Schema.Struct({
    token: Schema.optional(Schema.String),
  }),
);

export const callbackSearchSchema = createSchema(
  Schema.Struct({
    code: Schema.optional(Schema.String),
    state: Schema.optional(Schema.String),
  }),
);

export const decodeProvider = Schema.decodeUnknownSync(
  Schema.Literals(["google", "github"]),
);

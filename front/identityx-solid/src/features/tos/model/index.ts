import {
  createSchema,
  minLength,
  Schema,
} from "@trieoh/front-core-solid/effect-schema";

export const tosSchema = createSchema(
  Schema.Struct({
    summary: Schema.String.pipe(
      minLength(1, { message: "Say what changed. It's public." }),
    ),
    content: Schema.String.pipe(
      minLength(1, { message: "Enter the terms of service content." }),
    ),
  }),
);

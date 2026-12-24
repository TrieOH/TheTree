import {
  createSchema,
  minLength,
  Schema,
} from "@trieoh/front-core-solid/effect-schema";

export const tosSchema = createSchema(
  Schema.Struct({
    content: Schema.String.pipe(
      minLength(1, { message: "Enter the terms of service content." }),
    ),
  }),
);

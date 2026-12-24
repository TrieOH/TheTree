import { Schema, createSchema, minLength } from "@trieoh/front-core-solid";

export const apiKeyCreateSchema = createSchema(
  Schema.Struct({
    name: Schema.String.pipe(
      minLength(3, { message: "Name must be at least 3 characters long" }),
    ),
  }),
);

export interface ApiKeyCreateI {
  name: string;
}

export interface ApiKeyI {
  id: string;
  name: string;
  prefix: string;
  created_at: string;
  revoked_at: string | undefined;
}

export interface ApiKeyCreateResponseI extends ApiKeyI {
  key: string;
}

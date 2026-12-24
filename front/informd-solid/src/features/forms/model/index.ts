import type { CreateFormRequest, Form, FormStatus } from "@trieoh/informd-api/schemas";
import { Schema, createSchema, minLength } from "@trieoh/front-core-solid";

export type FormStatusI = FormStatus;

export const formCreateSchema = createSchema(
  Schema.Struct({
    title: Schema.String.pipe(
      minLength(3, { message: "Title must be at least 3 characters long" }),
    ),
  }),
);

export type FormCreateI = CreateFormRequest;

export interface FormI extends Omit<Form, "status"> {
  status: FormStatusI;
}

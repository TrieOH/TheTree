import { Schema, createSchema, minLength } from "@trieoh/front-core-solid";

const stepTitle = Schema.String.annotate({ message: "Title is required" }).pipe(
  minLength(3, { message: "Title must be at least 3 characters long" }),
);

const stepFields = {
  title: stepTitle,
  description: Schema.optional(Schema.NullOr(Schema.String)),
  position_hint: Schema.Number.annotate({
    message: "Position hint is required",
  }),
};

export const stepCreateSchema = createSchema(Schema.Struct(stepFields));

export interface StepCreateI {
  title: string;
  description?: string | null;
  position_hint: number;
}

export const stepUpdateSchema = createSchema(
  Schema.Struct({
    id: Schema.String.annotate({ message: "ID is required" }),
    ...stepFields,
  }),
);

export interface StepUpdateI extends StepCreateI {
  id: string;
}

export interface StepI extends StepUpdateI {
  form_id: string;
}

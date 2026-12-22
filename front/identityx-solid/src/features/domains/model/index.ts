import {
  createSchema,
  minLength,
  Schema,
} from "@trieoh/front-core-solid/effect-schema";

export const domainSchema = createSchema(
  Schema.Struct({
    domain: Schema.String.pipe(
      minLength(1, { message: "Enter a domain hostname." }),
    ),
  }),
);

export function formatTimestamp(value?: string | null): string | undefined {
  if (!value) return undefined;
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return undefined;
  return date.toLocaleString(undefined, {
    dateStyle: "medium",
    timeStyle: "short",
  });
}

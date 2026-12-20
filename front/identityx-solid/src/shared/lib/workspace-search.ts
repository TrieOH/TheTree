import {
  createSchema,
  pattern,
  Schema,
} from "@trieoh/front-core-solid/effect-schema";
const workspaceSchema = createSchema(
  Schema.Struct({
    org: Schema.optional(Schema.String.pipe(pattern(/^[a-zA-Z0-9_-]+$/))),
  }),
);

export function workspaceSearch(search: Record<string, unknown>) {
  const parsed = workspaceSchema.safeParse(search);
  return parsed.success ? parsed.data : {};
}

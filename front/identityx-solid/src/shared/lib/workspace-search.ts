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

export function organizationLink(organizationID: string) {
  return { to: "/admin/$organizationID" as const, params: { organizationID } };
}

export function projectLink(projectID: string, org?: string | null) {
  return {
    to: "/admin/projects/$projectID" as const,
    params: { projectID },
    search: { org: org ?? undefined },
  };
}

export function workspaceLink(organizationID?: string | null) {
  if (!organizationID) return { to: "/admin/projects" as const };
  return organizationLink(organizationID);
}

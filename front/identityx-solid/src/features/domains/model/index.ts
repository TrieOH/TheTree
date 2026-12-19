import {
  createSchema,
  minLength,
  Schema,
} from "@trieoh/front-core-solid/effect-schema";
import type { Project } from "@trieoh/identityx-api/schemas";
import { scopedProjectsQueryOptions } from "@/features/projects/api";
import { appQueryClient } from "@/shared/lib/query-client";

export const domainSchema = createSchema(
  Schema.Struct({
    domain: Schema.String.pipe(
      minLength(1, { message: "Enter a domain hostname." }),
    ),
  }),
);

export function updateCachedProject(
  updated: Project,
  organizationId?: string,
) {
  const replace = (prev: Project[] | undefined) =>
    prev?.map((item) => (item.id === updated.id ? updated : item));

  appQueryClient.setQueryData<Project[]>(
    scopedProjectsQueryOptions(organizationId).queryKey,
    replace,
  );
  if (organizationId) {
    appQueryClient.setQueryData<Project[]>(
      scopedProjectsQueryOptions(undefined).queryKey,
      replace,
    );
  }
}

export function formatTimestamp(value?: string | null): string | undefined {
  if (!value) return undefined;
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return undefined;
  return date.toLocaleString(undefined, {
    dateStyle: "medium",
    timeStyle: "short",
  });
}

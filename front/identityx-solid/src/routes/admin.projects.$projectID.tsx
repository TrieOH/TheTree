import { createFileRoute } from "@tanstack/solid-router";
import { scopedProjectsQueryOptions } from "@/features/projects/api";
import { ProjectLayout } from "@/features/projects/ui/ProjectLayout";
import { createSchema, pattern, Schema } from "@trieoh/front-core-solid/effect-schema";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";

const projectSearchSchema = createSchema(
  Schema.Struct({
    org: Schema.optional(Schema.String.pipe(pattern(/^[a-zA-Z0-9_-]+$/))),
  }),
);

export const Route = createFileRoute("/admin/projects/$projectID")({
  validateSearch: (search) => {
    const parsed = projectSearchSchema.safeParse(search);
    return parsed.success ? parsed.data : {};
  },
  loaderDeps: ({ search }) => ({ org: search.org }),
  loader: ({ deps }) =>
    warmQuery(appQueryClient, scopedProjectsQueryOptions(deps.org)),
  component: RouteComponent,
});

function RouteComponent() {
  const params = Route.useParams();
  const search = Route.useSearch();
  return (
    <ProjectLayout
      organizationId={search().org}
      projectId={params().projectID}
    />
  );
}

import { createFileRoute } from "@tanstack/solid-router";
import { NotFound } from "@/features/admin/shell/NotFound";
import { projectQueryOptions } from "@/features/projects/api";
import { ProjectLayout } from "@/features/projects/ui/ProjectLayout";
import { workspaceSearch } from "@/shared/lib/workspace-search";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";

export const Route = createFileRoute("/admin/projects/$projectID")({
  validateSearch: workspaceSearch,
  loaderDeps: ({ search }) => ({ org: search.org }),
  loader: ({ params, deps }) =>
    warmQuery(appQueryClient, projectQueryOptions(params.projectID, deps.org)),
  component: RouteComponent,
  notFoundComponent: NotFound,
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

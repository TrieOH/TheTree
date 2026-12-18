import { createFileRoute } from "@tanstack/solid-router";
import { scopedProjectsQueryOptions } from "@/features/projects/api";
import { ProjectLayout } from "@/features/projects/ui/ProjectLayout";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";

export const Route = createFileRoute("/admin/projects/$projectID")({
  validateSearch: (search: Record<string, unknown>): { org?: string } =>
    typeof search.org === "string" && /^[a-zA-Z0-9_-]+$/.test(search.org)
      ? { org: search.org }
      : {},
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

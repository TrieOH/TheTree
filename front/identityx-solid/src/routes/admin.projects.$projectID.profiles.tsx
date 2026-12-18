import { createFileRoute } from "@tanstack/solid-router";
import { projectResourcesQueryOptions } from "@/features/projects/api";
import { ProjectResourcePage } from "@/features/projects/ui/ProjectResourcePage";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";

export const Route = createFileRoute("/admin/projects/$projectID/profiles")({
  loader: ({ params }) =>
    warmQuery(
      appQueryClient,
      projectResourcesQueryOptions(params.projectID, "profiles"),
    ),
  component: RouteComponent,
});

function RouteComponent() {
  const params = Route.useParams();
  return (
    <ProjectResourcePage projectId={params().projectID} section="profiles" />
  );
}

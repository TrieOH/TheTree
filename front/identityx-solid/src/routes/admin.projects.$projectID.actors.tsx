import { createFileRoute } from "@tanstack/solid-router";
import { projectActorsQueryOptions } from "@/features/projects/api";
import { ProjectActorsPage } from "@/features/projects/ui/ProjectActorsPage";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";

export const Route = createFileRoute("/admin/projects/$projectID/actors")({
  loader: ({ params }) =>
    warmQuery(appQueryClient, projectActorsQueryOptions(params.projectID)),
  component: RouteComponent,
});

function RouteComponent() {
  const params = Route.useParams();
  return <ProjectActorsPage projectId={params().projectID} />;
}

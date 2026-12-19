import { createFileRoute } from "@tanstack/solid-router";
import { projectProfileSchemaQueryOptions } from "@/features/profiles/api/schema";
import { ProjectProfilesPage } from "@/features/profiles/ui/ProjectProfilesPage";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";

export const Route = createFileRoute("/admin/projects/$projectID/profiles")({
  loader: ({ params }) =>
    warmQuery(
      appQueryClient,
      projectProfileSchemaQueryOptions(params.projectID),
    ),
  component: RouteComponent,
});

function RouteComponent() {
  const params = Route.useParams();
  return <ProjectProfilesPage projectId={params().projectID} />;
}

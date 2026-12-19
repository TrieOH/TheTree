import { createFileRoute } from "@tanstack/solid-router";
import { projectOAuthProvidersQueryOptions } from "@/features/oauth/api";
import { ProjectOAuthPage } from "@/features/oauth/ui/ProjectOAuthPage";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";

export const Route = createFileRoute("/admin/projects/$projectID/oauth")({
  loader: ({ params }) =>
    warmQuery(
      appQueryClient,
      projectOAuthProvidersQueryOptions(params.projectID),
    ),
  component: RouteComponent,
});

function RouteComponent() {
  const params = Route.useParams();
  return <ProjectOAuthPage projectId={params().projectID} />;
}

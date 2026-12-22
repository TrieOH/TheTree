import { createFileRoute } from "@tanstack/solid-router";
import { projectApiKeysQueryOptions } from "@/features/api-keys/api";
import { ProjectApiKeysPage } from "@/features/api-keys/ui/ProjectApiKeysPage";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";

export const Route = createFileRoute("/admin/projects/$projectID/api-keys")({
  loader: ({ params }) =>
    warmQuery(appQueryClient, projectApiKeysQueryOptions(params.projectID)),
  component: RouteComponent,
});

function RouteComponent() {
  const params = Route.useParams();
  return <ProjectApiKeysPage projectId={params().projectID} />;
}

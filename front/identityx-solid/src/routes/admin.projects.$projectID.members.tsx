import { createFileRoute } from "@tanstack/solid-router";
import { projectMembersQueryOptions } from "@/features/projects/api";
import { ProjectMembersPage } from "@/features/projects/ui/ProjectMembersPage";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";

export const Route = createFileRoute("/admin/projects/$projectID/members")({
  loader: ({ params }) =>
    warmQuery(appQueryClient, projectMembersQueryOptions(params.projectID)),
  component: RouteComponent,
});

function RouteComponent() {
  const params = Route.useParams();
  return <ProjectMembersPage projectId={params().projectID} />;
}

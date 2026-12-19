import { createFileRoute, useSearch } from "@tanstack/solid-router";
import { projectMembersQueryOptions } from "@/features/projects/api";
import { ProjectMembersPage } from "@/features/projects/ui/ProjectMembersPage";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";

export const Route = createFileRoute("/admin/projects/$projectID/members")({
  loader: ({ params, location }) => {
    const org = new URLSearchParams(location.searchStr).get("org") ?? undefined;
    return warmQuery(
      appQueryClient,
      projectMembersQueryOptions(params.projectID, org),
    );
  },
  component: RouteComponent,
});

function RouteComponent() {
  const params = Route.useParams();
  const search = Route.useSearch();
  return (
    <ProjectMembersPage
      projectId={params().projectID}
      organizationId={search().org}
    />
  );
}

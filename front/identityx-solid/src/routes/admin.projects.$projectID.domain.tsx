import { createFileRoute } from "@tanstack/solid-router";
import { ProjectDomainPage } from "@/features/domains/ui/ProjectDomainPage";

export const Route = createFileRoute("/admin/projects/$projectID/domain")({
  component: RouteComponent,
});

function RouteComponent() {
  const params = Route.useParams();
  const search = Route.useSearch();
  return (
    <ProjectDomainPage
      projectId={params().projectID}
      organizationId={search().org}
    />
  );
}

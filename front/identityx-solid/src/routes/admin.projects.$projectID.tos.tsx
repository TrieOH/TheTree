import { createFileRoute } from "@tanstack/solid-router";
import { ProjectTosPage } from "@/features/tos/ui/ProjectTosPage";

export const Route = createFileRoute("/admin/projects/$projectID/tos")({
  component: RouteComponent,
});

function RouteComponent() {
  const params = Route.useParams();
  return <ProjectTosPage projectId={params().projectID} />;
}

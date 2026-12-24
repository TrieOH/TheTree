import { createFileRoute } from "@tanstack/solid-router";
import { ProjectSettingsPage } from "@/features/projects/ui/ProjectSettingsPage";

export const Route = createFileRoute("/admin/projects/$projectID/settings")({
  component: RouteComponent,
});

function RouteComponent() {
  const params = Route.useParams();
  return <ProjectSettingsPage projectId={params().projectID} />;
}

import { createFileRoute } from "@tanstack/solid-router";
import { loadProjectActors } from "@/features/projects/api/load";
import { ProjectActorsPage } from "@/features/projects/ui/ProjectActorsPage";
import { briefly } from "@/shared/lib/route-data";

export const Route = createFileRoute("/admin/projects/$projectID/actors")({
  loader: ({ params }) => briefly(loadProjectActors(params.projectID)),
  component: RouteComponent,
});

function RouteComponent() {
  const params = Route.useParams();
  return <ProjectActorsPage projectId={params().projectID} />;
}

import { createFileRoute } from "@tanstack/solid-router";
import { projectEmailTemplatesQueryOptions } from "@/features/emails/api";
import { ProjectEmailsPage } from "@/features/emails/ui/ProjectEmailsPage";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";

export const Route = createFileRoute("/admin/projects/$projectID/emails")({
  loader: ({ params }) =>
    warmQuery(
      appQueryClient,
      projectEmailTemplatesQueryOptions(params.projectID),
    ),
  component: RouteComponent,
});

function RouteComponent() {
  const params = Route.useParams();
  return <ProjectEmailsPage projectId={params().projectID} />;
}

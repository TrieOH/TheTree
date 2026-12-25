import { createFileRoute } from "@tanstack/solid-router";
import { loadOrganization } from "@/features/organizations/api/load";
import { OrganizationPage } from "@/features/organizations/ui/OrganizationPage";
import { briefly } from "@/shared/lib/route-data";

export const Route = createFileRoute("/admin/$organizationID")({
  loader: ({ params }) => briefly(loadOrganization(params.organizationID)),
  component: RouteComponent,
});

function RouteComponent() {
  const params = Route.useParams();
  return <OrganizationPage organizationId={params().organizationID} />;
}

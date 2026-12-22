import { createFileRoute } from "@tanstack/solid-router";
import {
  organizationProjectsQueryOptions,
  organizationQueryOptions,
  organizationsQueryOptions,
} from "@/features/organizations/api";
import { OrganizationPage } from "@/features/organizations/ui/OrganizationPage";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQueries } from "@/shared/lib/route-data";

export const Route = createFileRoute("/admin/$organizationID")({
  loader: ({ params }) => {
    void warmQueries(appQueryClient, [
      organizationsQueryOptions(),
      organizationQueryOptions(params.organizationID),
      organizationProjectsQueryOptions(params.organizationID),
    ]);
  },
  component: RouteComponent,
});

function RouteComponent() {
  const params = Route.useParams();
  return <OrganizationPage organizationId={params().organizationID} />;
}

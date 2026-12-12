import { createFileRoute } from "@tanstack/solid-router";
import { organizationsQueryOptions } from "@/features/organizations/api";
import { OrganizationsPage } from "@/features/organizations/ui/OrganizationsPage";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";

export const Route = createFileRoute("/admin/")({
  loader: () => warmQuery(appQueryClient, organizationsQueryOptions()),
  component: OrganizationsPage,
});

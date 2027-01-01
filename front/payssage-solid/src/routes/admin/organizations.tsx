import { createFileRoute } from "@tanstack/solid-router";
import { organizationsSearch } from "@/features/organizations/model/organization";
import { OrganizationsPage } from "@/features/organizations/ui/OrganizationsPage";

export const Route = createFileRoute("/admin/organizations")({
  validateSearch: organizationsSearch,
  component: OrganizationsPage,
});

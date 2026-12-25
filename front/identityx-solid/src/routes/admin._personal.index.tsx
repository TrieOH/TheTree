import { createFileRoute } from "@tanstack/solid-router";
import { OrganizationsPage } from "@/features/organizations/ui/OrganizationsPage";

export const Route = createFileRoute("/admin/_personal/")({
  component: OrganizationsPage,
});

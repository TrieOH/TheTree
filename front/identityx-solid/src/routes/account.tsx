import { createFileRoute } from "@tanstack/solid-router";
import { AccountPage } from "@/features/account/ui/AccountPage";
import { workspaceSearch } from "@/shared/lib/workspace-search";

export const Route = createFileRoute("/account")({
  validateSearch: workspaceSearch,
  component: RouteComponent,
});

function RouteComponent() {
  const search = Route.useSearch();
  return <AccountPage organizationId={search().org} />;
}

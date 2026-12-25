import { createFileRoute } from "@tanstack/solid-router";
import { IntrospectPage } from "@/features/introspect/ui/IntrospectPage";
import { workspaceSearch } from "@/shared/lib/workspace-search";

export const Route = createFileRoute("/introspect")({
  head: () => ({
    meta: [
      {
        title: `Introspect - ${import.meta.env.VITE_APP_TITLE || "IdentityX"}`,
      },
    ],
  }),
  validateSearch: workspaceSearch,
  component: RouteComponent,
});

function RouteComponent() {
  const search = Route.useSearch();
  return <IntrospectPage organizationId={search().org} />;
}

import { createFileRoute } from "@tanstack/solid-router";
import { SetupPage } from "@/features/auth/ui/SetupPage";

export const Route = createFileRoute("/auth/setup")({
  component: RouteComponent,
});

function RouteComponent() {
  const search = Route.useSearch();
  return <SetupPage redirect={search().redirect} />;
}

import { createFileRoute, redirect } from "@tanstack/solid-router";

// Metrics is now part of each service's page and of Plan usage; old links still work.
export const Route = createFileRoute("/metrics")({
  beforeLoad: () => {
    throw redirect({ to: "/services", replace: true });
  },
});

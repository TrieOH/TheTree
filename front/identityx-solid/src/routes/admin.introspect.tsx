import { createFileRoute, redirect } from "@tanstack/solid-router";

// The page used to live in the console. Keeps old links working.
export const Route = createFileRoute("/admin/introspect")({
  beforeLoad: () => {
    throw redirect({ to: "/introspect", replace: true });
  },
});

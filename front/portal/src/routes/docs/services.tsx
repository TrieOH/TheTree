import { createFileRoute, redirect } from "@tanstack/solid-router";

// Services' docs are part of Guides now; old links still work.
export const Route = createFileRoute("/docs/services")({
  beforeLoad: () => {
    throw redirect({ to: "/docs/guides", replace: true });
  },
});

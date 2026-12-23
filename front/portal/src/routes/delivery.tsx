import { createFileRoute, redirect } from "@tanstack/solid-router";

// Shipping used to be called Delivery; old links still work.
export const Route = createFileRoute("/delivery")({
  beforeLoad: () => {
    throw redirect({ to: "/shipping", replace: true });
  },
});

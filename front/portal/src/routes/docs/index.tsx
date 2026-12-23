import { createFileRoute, redirect } from "@tanstack/solid-router";

export const Route = createFileRoute("/docs/")({
  beforeLoad: () => {
    throw redirect({ to: "/docs/$category", params: { category: "onboarding" }, replace: true });
  },
});

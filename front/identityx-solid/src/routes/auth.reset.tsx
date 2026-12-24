import { createFileRoute, redirect } from "@tanstack/solid-router";
import { authTokenSearchSchema } from "@/features/auth/model/search";

export const Route = createFileRoute("/auth/reset")({
  validateSearch: authTokenSearchSchema,
  beforeLoad: ({ search }) => {
    throw redirect({ to: "/auth/reset-password", search, replace: true });
  },
});

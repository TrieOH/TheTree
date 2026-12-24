import { createFileRoute, redirect } from "@tanstack/solid-router";
import { authTokenSearchSchema } from "@/features/auth/model/search";

export const Route = createFileRoute("/auth/verify")({
  validateSearch: authTokenSearchSchema,
  beforeLoad: ({ search }) => {
    throw redirect({ to: "/auth/verify-email", search, replace: true });
  },
});

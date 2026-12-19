import { createFileRoute, redirect } from "@tanstack/react-router";
import * as z from "zod";

export const Route = createFileRoute("/auth_/verify")({
  validateSearch: (search) =>
    z.object({ token: z.string().catch("") }).parse(search),
  beforeLoad: ({ search }) => {
    throw redirect({
      to: "/auth/verify-email",
      search: { token: search.token },
      replace: true,
    });
  },
});

import { createFileRoute } from "@tanstack/solid-router";
import { InvitePage } from "@/features/admin/shell/InvitePage";

export const Route = createFileRoute("/invite")({
  component: InvitePage,
});

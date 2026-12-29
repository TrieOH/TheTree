import { createFileRoute } from "@tanstack/solid-router";
import { AccountPage } from "@/features/account/ui/AccountPage";

export const Route = createFileRoute("/admin/account")({
  component: AccountPage,
});

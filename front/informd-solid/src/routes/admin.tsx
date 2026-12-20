import { createFileRoute, Outlet } from "@tanstack/solid-router";
import { AdminLayout } from "@/features/admin/ui/admin-layout";
import { requireAuth } from "@/features/auths/lib/route-guard";

export const Route = createFileRoute("/admin")({
  beforeLoad: requireAuth,
  component: () => (
    <AdminLayout>
      <Outlet />
    </AdminLayout>
  ),
});

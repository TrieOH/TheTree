import { createFileRoute, Navigate, Outlet } from "@tanstack/solid-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Show } from "solid-js";
import { requireAuth } from "@/features/auth/model/route-guard";
import { workspaceSearch } from "@/features/admin/model/workspace";
import { AdminNotFound } from "@/features/admin/shell/AdminNotFound";
import { AdminShell } from "@/features/admin/shell/AdminShell";
import { keepCacheOf } from "@/shared/lib/cache-owner";

export const Route = createFileRoute("/admin")({
  beforeLoad: (from) => {
    requireAuth(from);
    keepCacheOf(from.context.session?.service.profile()?.id);
  },
  validateSearch: workspaceSearch,
  component: AdminLayout,
  notFoundComponent: AdminNotFound,
});
function AdminLayout() {
  const { isAuthenticated } = useAuth();
  return (
    <Show when={isAuthenticated()} fallback={<Navigate to="/auth" replace />}>
      <AdminShell>
        <Outlet />
      </AdminShell>
    </Show>
  );
}

import { createFileRoute, Outlet, useLocation } from "@tanstack/solid-router";
import { AdminShell } from "@/features/admin/shell/AdminShell";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { createEffect, Show } from "solid-js";

export const Route = createFileRoute("/admin")({
  head: () => ({ meta: [{ title: "Dashboard - IdentityX" }] }),
  component: Admin,
});

function Admin() {
  const { isInitializing, isAuthenticated } = useAuth();
  const navigate = Route.useNavigate();
  const location = useLocation();

  createEffect(
    () => !isInitializing() && !isAuthenticated(),
    (signedOut) => {
      if (signedOut)
        void navigate({
          to: "/auth",
          search: { redirect: location().href },
          replace: true,
        });
    },
  );
  return (
    <div class="ix ix-admin min-h-svh bg-background font-body text-sm tracking-[-0.016em] text-foreground">
      <Show
        when={!isInitializing() && isAuthenticated()}
        fallback={
          <p role="status" class="grid min-h-svh place-items-center">
            Checking session…
          </p>
        }
      >
        <AdminShell>
          <Outlet />
        </AdminShell>
      </Show>
    </div>
  );
}

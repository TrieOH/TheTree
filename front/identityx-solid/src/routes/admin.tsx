import {
  createFileRoute,
  Outlet,
  useLocation,
  useNavigate,
} from "@tanstack/solid-router";
import { AdminShell } from "@/features/admin/shell/AdminShell";
import { NotFound } from "@/features/admin/shell/NotFound";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { createEffect, Show, untrack } from "solid-js";

export const Route = createFileRoute("/admin")({
  head: () => ({ meta: [{ title: `Dashboard - ${import.meta.env.VITE_APP_TITLE || "IdentityX"}` }] }),
  component: Admin,
  notFoundComponent: NotFound,
});

function Admin() {
  const { isInitializing, isAuthenticated } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();

  createEffect(
    () => !isInitializing() && !isAuthenticated(),
    (signedOut) => {
      if (!signedOut) return;
      const href = untrack(() => location().href);
      if (!href.startsWith("/admin")) return;
      queueMicrotask(
        () =>
          void navigate({
            to: "/auth",
            search: { redirect: href },
            replace: true,
          }),
      );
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

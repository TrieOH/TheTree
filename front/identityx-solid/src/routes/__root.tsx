import {
  createRootRoute,
  lazyRouteComponent,
  Outlet,
} from "@tanstack/solid-router";
import { RouteError } from "@/features/admin/shell/RouteError";
import { OverlayScrollbar, Toaster } from "@trieoh/ui-solid";

export const Route = createRootRoute({
  errorComponent: (props) => (
    <main class="ix ix-admin min-h-svh bg-background">
      <RouteError {...props} />
    </main>
  ),
  // Loaded only when needed: it brings the top bar, which the home page does not use.
  notFoundComponent: lazyRouteComponent(
    () => import("@/features/admin/shell/NotFound"),
    "NotFoundPage",
  ),
  component: () => (
    <>
      <Outlet />
      <OverlayScrollbar />
      <Toaster />
    </>
  ),
});

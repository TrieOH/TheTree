import { createRootRoute, Outlet } from "@tanstack/solid-router";
import { OverlayScrollbar, Toaster } from "@trieoh/ui-solid";

export const Route = createRootRoute({
  component: () => (
    <>
      <Outlet />
      <OverlayScrollbar />
      <Toaster />
    </>
  ),
});

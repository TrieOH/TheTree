import { createRootRoute, Outlet } from "@tanstack/solid-router";
import { Toaster } from "@trieoh/ui-solid";

export const Route = createRootRoute({
  component: () => (
    <>
      <Outlet />
      <Toaster />
    </>
  ),
});

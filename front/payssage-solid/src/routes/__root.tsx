import type { RouterSession } from "@trieoh/front-core-solid";
import { OverlayScrollbar } from "@trieoh/ui-solid";
import {
  createRootRouteWithContext,
  lazyRouteComponent,
  Outlet,
} from "@tanstack/solid-router";

export const Route = createRootRouteWithContext<{ session?: RouterSession }>()({
  component: () => (
    <>
      <Outlet />
      <OverlayScrollbar />
    </>
  ),
  notFoundComponent: lazyRouteComponent(
    () => import("@/features/home/NotFoundPage"),
    "NotFoundPage",
  ),
});

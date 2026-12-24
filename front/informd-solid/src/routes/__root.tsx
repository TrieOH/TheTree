import {
  HeadContent,
  Outlet,
  createRootRouteWithContext,
} from "@tanstack/solid-router";
import { AuthContextUpdater, type RouterSession } from "@trieoh/front-core-solid";
import { Toaster } from "@trieoh/ui-solid";

const title = import.meta.env.VITE_APP_TITLE ?? "Informd";

export const Route = createRootRouteWithContext<{ session?: RouterSession }>()({
  head: () => ({ meta: [{ title }] }),
  component: () => (
    <>
      <HeadContent />
      <AuthContextUpdater>
        <Outlet />
      </AuthContextUpdater>
      <Toaster />
    </>
  ),
});

import { Show } from "solid-js";
import { Footer } from "@/widgets/landing/ui/Footer";
import {
  HeadContent,
  Outlet,
  useMatches,
  createRootRouteWithContext,
} from "@tanstack/solid-router";
import type { RouterSession } from "@trieoh/front-core-solid";
import { OverlayScrollbar } from "@/widgets/ui/OverlayScrollbar";
import { AuthContextUpdater } from "@trieoh/front-core-solid";
import { Toaster } from "@/shared/ui/toast";
import { LazyNavigationDock } from "@/widgets/ui/LazyNavigationDock";
import { UploadQueueProvider } from "@/features/upload-queue";
import { requireConfiguredProfile } from "@/features/auths/lib/route-guard";
import { NotFoundPage, RootError } from "@/widgets/ui/RouteStatus";
import { PageFrame } from "@/widgets/ui/PageFrame";
import { ServiceStatusBanner } from "@/widgets/ui/ServiceStatusBanner";

// The root route: the site-wide layout every route renders inside, plus the
// not-found and error boundaries. <HeadContent /> renders whatever the matched
// routes declare in their `head` options (titles here).
export const Route = createRootRouteWithContext<{ session?: RouterSession }>()({
  beforeLoad: requireConfiguredProfile,
  head: () => ({ meta: [{ title: import.meta.env.VITE_APP_TITLE || "Univents" }] }),
  component: () => (
    <>
      <HeadContent />
      <AuthContextUpdater>
        <UploadQueueProvider>
          <RouteContent />
        </UploadQueueProvider>
      </AuthContextUpdater>
      <OverlayScrollbar />
      <LazyNavigationDock />
      <ServiceStatusBanner />
      <Toaster />
    </>
  ),
  notFoundComponent: NotFoundPage,
  errorComponent: RootError,
});

function RouteContent() {
  const visible = useMatches({
    select: (matches) =>
      matches.some((match) => match.staticData?.publicFooter),
  });
  return (
    <div class={visible() ? "flex min-h-dvh flex-col" : "contents"}>
      <PageFrame class={visible() ? "flex-1" : undefined}>
        <Outlet />
      </PageFrame>
      <Show when={visible()}>
        <Footer />
      </Show>
    </div>
  );
}

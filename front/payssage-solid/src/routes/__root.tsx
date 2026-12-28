import type { RouterSession } from "@trieoh/front-core-solid";
import { OverlayScrollbar } from "@trieoh/ui-solid";
import {
  createRootRouteWithContext,
  Link,
  Outlet,
} from "@tanstack/solid-router";
export const Route = createRootRouteWithContext<{ session?: RouterSession }>()({
  component: () => (
    <>
      <Outlet />
      <OverlayScrollbar />
    </>
  ),
  notFoundComponent: () => (
    <main id="main-content" tabindex={-1} class="container mx-auto px-5 py-24">
      <h1 class="text-3xl">Página não encontrada</h1>
      <Link class="text-ink underline" to="/">
        Voltar ao início
      </Link>
    </main>
  ),
});

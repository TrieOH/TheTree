import type { AnyRouter } from "@tanstack/solid-router";
import { projectItems } from "@/features/projects/model/navigation";

const pages: string[] = [
  "/admin/_personal",
  "/admin/_personal/projects/",
  "/admin/_personal/",
  "/admin/$organizationID",
  "/admin/projects/$projectID",
  ...projectItems.map((item) => item.to),
  "/introspect",
  "/account",
];

/**
 * Fetches the code of the console's pages one by one while the browser is idle,
 * so the first visit to each opens as fast as the next ones.
 */
export function preloadConsolePages(router: AnyRouter): () => void {
  // Safari has no requestIdleCallback.
  const whenIdle =
    window.requestIdleCallback ?? ((run: () => void) => setTimeout(run, 100));
  const queue = [...pages];
  let stopped = false;

  async function next() {
    const page = queue.shift();
    if (stopped || !page) return;
    const route = router.routesById[page];
    try {
      if (route) await router.loadRouteChunk(route);
    } catch {
      // Opening the page asks for it again, and shows what went wrong.
    }
    whenIdle(() => void next());
  }

  whenIdle(() => void next());
  return () => {
    stopped = true;
  };
}

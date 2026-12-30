import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from "@tanstack/solid-router";
import { cleanup, render } from "@solidjs/testing-library";
import { afterEach, expect, it, vi } from "vitest";

afterEach(cleanup);

// The error screen takes the crash away from the browser, so the router has to
// hand it over (App.tsx passes `reportCrash`).
it("hands over a crash that the error screen shows", async () => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  const crash = new TypeError("seat is undefined");
  const onCatch = vi.fn();
  const root = createRootRoute();
  const page = createRoute({
    getParentRoute: () => root,
    path: "/",
    component: () => {
      throw crash;
    },
  });
  const router = createRouter({
    routeTree: root.addChildren([page]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    defaultErrorComponent: () => <p>Algo deu errado</p>,
    defaultOnCatch: onCatch,
  });
  const screen = render(() => <RouterProvider router={router as never} />);

  await screen.findByText("Algo deu errado");
  expect(onCatch.mock.calls[0][0]).toBe(crash);
});

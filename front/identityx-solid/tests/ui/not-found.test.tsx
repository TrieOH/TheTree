import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  RouterProvider,
} from "@tanstack/solid-router";
import { cleanup, render, screen } from "@solidjs/testing-library";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { NotFound, NotFoundPage } from "@/features/admin/shell/NotFound";

const session = vi.hoisted(() => ({ initializing: false, signedIn: true }));

vi.mock("@trieoh/identityx-sdk-ts-solid", () => ({
  useAuth: () => ({
    isInitializing: () => session.initializing,
    isAuthenticated: () => session.signedIn,
  }),
}));
vi.mock("@/features/admin/shell/TopBar", () => ({
  TopBar: () => <header>Top bar</header>,
}));

/** Same nesting as the app: the root, the console and an open project. */
function open(address: string) {
  const root = createRootRoute({ notFoundComponent: NotFoundPage });
  const admin = createRoute({
    getParentRoute: () => root,
    path: "/admin",
    notFoundComponent: NotFound,
    component: () => (
      <div>
        <p>Console</p>
        <Outlet />
      </div>
    ),
  });
  const project = createRoute({
    getParentRoute: () => admin,
    path: "/projects/$projectID",
    notFoundComponent: NotFound,
    component: () => (
      <div>
        <p>Side menu</p>
        <Outlet />
      </div>
    ),
  });
  const actors = createRoute({
    getParentRoute: () => project,
    path: "/actors",
    component: () => <p>Actors</p>,
  });
  const router = createRouter({
    routeTree: root.addChildren([
      admin.addChildren([project.addChildren([actors])]),
    ]),
    history: createMemoryHistory({ initialEntries: [address] }),
  });
  render(() => <RouterProvider router={router} />);
}

beforeEach(() => {
  session.initializing = false;
  session.signedIn = true;
});
afterEach(cleanup);

it("keeps the project's menu around an address the project does not have", async () => {
  open("/admin/projects/p1/nope");
  expect(await screen.findByText("Page not found")).not.toBeNull();
  expect(screen.queryByText("Side menu")).not.toBeNull();
  expect(screen.queryByText("Top bar")).toBeNull();
});

it("is a whole page anywhere else, and never repeats the address", async () => {
  open("/call-this-number-now");
  expect(await screen.findByText("Page not found")).not.toBeNull();
  expect(screen.queryByText("Top bar")).not.toBeNull();
  expect(screen.queryByText("Console")).toBeNull();
  expect(document.body.textContent).not.toContain("call-this-number");
});

it("sends visitors home and members to their workspace", async () => {
  open("/nope");
  const workspace = await screen.findByRole("link", {
    name: "Go to workspace",
  });
  expect(workspace.getAttribute("href")).toBe("/admin/projects");
  cleanup();
  session.signedIn = false;
  open("/nope");
  const home = await screen.findByRole("link", { name: "Go to home" });
  expect(home.getAttribute("href")).toBe("/");
});

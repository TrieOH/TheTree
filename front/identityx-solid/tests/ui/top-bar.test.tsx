import { cleanup, render, screen } from "@solidjs/testing-library";
import type { Project } from "@trieoh/identityx-api/schemas";
import { createSignal, flush } from "solid-js";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { TopBar } from "@/features/admin/shell/TopBar";

const session = vi.hoisted(() => ({ initializing: false, signedIn: true }));

vi.mock("@trieoh/identityx-sdk-ts-solid", () => ({
  useAuth: () => ({
    isInitializing: () => session.initializing,
    isAuthenticated: () => session.signedIn,
  }),
}));
vi.mock("@tanstack/solid-router", () => ({
  useLocation: () => () => ({ href: "/introspect" }),
  Link: (props: Record<string, unknown>) => (
    <a
      href={String(props.to)}
      class={props.class as string}
      aria-label={props["aria-label"] as string}
    >
      {props.children as string}
    </a>
  ),
}));
vi.mock("@/features/admin/shell/Account", () => ({
  Account: () => <button type="button">Account menu</button>,
}));
vi.mock("@/features/admin/shell/Inbox", () => ({
  Inbox: () => <button type="button">Notifications</button>,
}));

beforeEach(() => {
  session.initializing = false;
  session.signedIn = true;
});
afterEach(cleanup);

const controls = () =>
  [...document.querySelectorAll("header > div:last-child > *")].map(
    (item) => item.getAttribute("aria-label") ?? item.textContent,
  );

it("offers the same controls whatever is open", () => {
  const everywhere = [
    "Introspect",
    "Notifications",
    "Toggle color theme",
    "Account menu",
  ];
  const project = { id: "p1", name: "Acme Events" } as Project;
  render(() => <TopBar />);
  expect(controls()).toEqual(everywhere);
  cleanup();
  render(() => <TopBar title="Introspect" />);
  expect(controls()).toEqual(everywhere);
  cleanup();
  render(() => <TopBar project={project} onOpenMenu={() => {}} />);
  expect(controls()).toEqual(everywhere);
});

it("lets visitors sign in, with nothing that needs an account", () => {
  session.signedIn = false;
  render(() => <TopBar title="Introspect" />);
  expect(controls()).toEqual(["Introspect", "Toggle color theme", "Sign in"]);
  expect(screen.queryByText("Workspace")).toBeNull();
});

it("holds the title's place until the name arrives", () => {
  const [name, setName] = createSignal<string>();
  render(() => <TopBar title={name()} loading={!name()} />);
  const placeholder = document.querySelector("header .animate-pulse");
  expect(placeholder).not.toBeNull();
  setName("Coletivo Aurora");
  flush();
  expect(screen.queryByText("Coletivo Aurora")).not.toBeNull();
  expect(document.querySelector("header .animate-pulse")).toBeNull();
});

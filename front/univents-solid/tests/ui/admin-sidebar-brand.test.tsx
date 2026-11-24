import { fireEvent, render, screen, within } from "@solidjs/testing-library";
import { Sidebar } from "@trieoh/ui-solid";
import { createSignal } from "solid-js";
import { expect, it } from "vitest";

it("expands the sidebar from the brand mark and only links home when expanded", async () => {
  const [collapsed, setCollapsed] = createSignal(true);

  render(() => (
    <Sidebar
      title="Univents"
      brand={<a href="/">Univents, ir para o início</a>}
      collapsedBrand={<span data-testid="brand-mark">U</span>}
      sections={[]}
      collapsed={collapsed()}
      onCollapsedChange={setCollapsed}
    />
  ));

  const toggle = screen.getByRole("button", { name: "Expandir menu" });
  expect(toggle.querySelector("a")).toBeNull();
  fireEvent.click(within(toggle).getByTestId("brand-mark"));

  expect(await screen.findByRole("button", { name: "Recolher menu" })).toHaveAttribute("aria-expanded", "true");
  expect(screen.getByRole("link", { name: "Univents, ir para o início" })).toHaveAttribute("href", "/");
});

import { cleanup, fireEvent, render, waitFor, within } from "@solidjs/testing-library";
import { createSignal } from "solid-js";
import { afterEach, describe, expect, it } from "vitest";
import { createFilter } from "../../src/features/api-reference/filter";
import { loadApi } from "../../src/features/api-reference/model";
import { ApiNav } from "../../src/features/api-reference/ui/ApiNav";

afterEach(cleanup);

describe("API endpoint list", () => {
  it("opens groups on demand and marks the endpoint being read", async () => {
    const api = (await loadApi("payssage"))!;
    const tag = api.tags.find((t) => t.name === "orgs")!;
    const active = tag.operations[0];
    const { container } = render(() => {
      const [groups, setGroups] = createSignal<ReadonlySet<string>>(new Set());
      return (
        <ApiNav
          api={api}
          filter={createFilter()}
          active={active.id}
          openGroups={groups()}
          onGroup={(name) => setGroups(new Set([name]))}
          onGo={() => {}}
        />
      );
    });
    const view = within(container);
    const link = () => container.querySelector(`[data-nav-op="${active.id}"]`)!;

    // Closed: the group's routes are folded away.
    expect(link().closest("[inert]")).not.toBeNull();
    fireEvent.click(view.getByRole("button", { name: "Open or close orgs" }));
    await waitFor(() => expect(link().closest("[inert]")).toBeNull());
    expect(link().getAttribute("aria-current")).toBe("location");
    // Each route shows its method, colored per method.
    expect(link().querySelector("b")?.className).toMatch(/text-(ok|accent|warn|destructive)/);
  });

  it("filters by text and chips, opening the groups that match", async () => {
    const api = (await loadApi("payssage"))!;
    const filter = createFilter();
    const { container } = render(() => (
      <ApiNav api={api} filter={filter} active={null} openGroups={new Set()} onGroup={() => {}} onGo={() => {}} />
    ));
    const view = within(container);
    const total = api.tags.flatMap((t) => t.operations).length;

    fireEvent.input(view.getByLabelText("Filter endpoints"), { target: { value: "member" } });
    const shown = () => api.tags.flatMap((t) => t.operations).filter((op) => filter.matches(op));
    await waitFor(() => expect(shown().length).toBeLessThan(total));
    expect(shown().length).toBeGreaterThan(0);
    await waitFor(() => expect(container.textContent).toContain(`${shown().length} of ${total}`));
    const match = container.querySelector(`[data-nav-op="${shown()[0].id}"]`)!;
    expect(match.closest("[inert]")).toBeNull();
    expect(match.querySelector("mark")?.textContent?.toLowerCase()).toBe("member");

    fireEvent.click(view.getByRole("button", { name: "Filters" }));
    fireEvent.click(await view.findByRole("button", { name: "Public" }));
    await waitFor(() => expect(filter.chipCount()).toBe(1));
    expect(shown().every((op) => !op.auth.length)).toBe(true);
  });
});

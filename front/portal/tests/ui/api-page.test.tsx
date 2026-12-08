import { cleanup, fireEvent, render, waitFor, within } from "@solidjs/testing-library";
import { RouterProvider, createMemoryHistory, createRootRoute, createRouter } from "@tanstack/solid-router";
import { createSignal } from "solid-js";
import { afterEach, describe, expect, it } from "vitest";
import { loadApi, typeLabel } from "../../src/features/api-reference/model";
import { OperationSection } from "../../src/features/api-reference/ui/OperationSection";

window.scrollTo = () => {};
afterEach(cleanup);

describe("typeLabel", () => {
  it("reads like TypeScript", () => {
    expect(typeLabel({ ref: "Wallet" })).toBe("Wallet");
    expect(typeLabel({ type: "array", items: { ref: "Wallet" } })).toBe("Wallet[]");
    expect(typeLabel({ type: "string", format: "uuid", nullable: true })).toBe("string (uuid) | null");
    expect(typeLabel({ enum: ["open", "closed"] })).toBe('"open" | "closed"');
    expect(typeLabel({ type: "object", additionalProperties: { type: "string" } })).toBe("Record<string, string>");
  });
});

describe("API reference", () => {
  it("loads a service's model built from its spec", async () => {
    const api = await loadApi("payssage");

    expect(api?.title).toBe("Payssage API");
    expect(api?.tags.map((tag) => tag.name)).toContain("wallets");
    expect(api?.baseUrl).toBe("{API_URL}");
  });

  it("opens an endpoint to its tabs, with problems from the auth chain and the handler", async () => {
    const api = (await loadApi("payssage"))!;
    const op = api.tags.flatMap((tag) => tag.operations).find((o) => o.id === "listOrganizationMembers")!;
    const router = createRouter({
      routeTree: createRootRoute({
        component: () => {
          const [open, setOpen] = createSignal(false);
          return (
            <OperationSection op={op} service="payssage" api={api} open={open()} active={false} query="" onToggle={() => setOpen(!open())} />
          );
        },
      }),
      history: createMemoryHistory({ initialEntries: ["/"] }),
    });
    const { container } = render(() => <RouterProvider router={router} />);
    const view = within(container);

    fireEvent.click(await view.findByRole("button", { name: /List organization members/ }));
    // Opens on Request.
    expect(await view.findByText("organization_id")).toBeInTheDocument();
    expect(view.getByRole("tab", { name: "Request" }).getAttribute("aria-selected")).toBe("true");

    fireEvent.click(view.getByRole("tab", { name: "Response" }));
    await waitFor(() => expect(container.querySelector("a[href='#model-OrganizationMember']")?.textContent).toContain("OrganizationMember[]"));

    fireEvent.click(view.getByRole("tab", { name: /Problems/ }));
    await waitFor(() => expect(container.querySelector("a[href='/problems/shared/invalid-token']")).toBeNull());
    // As the served spec marks them (x-before-handler), never the 500 every endpoint answers.
    expect(view.getAllByText("before handler")).toHaveLength(op.before.filter((slug) => slug !== "internal-server-error").length);
    expect(view.queryByText("internal-server-error")).toBeNull();
    fireEvent.click(view.getByRole("button", { name: /invalid-token/ }));
    await waitFor(() => expect(container.querySelector("a[href='/problems/shared/invalid-token']")).not.toBeNull());
  });

  it("tries an endpoint from an address bar whose snippet follows the fields", async () => {
    const api = (await loadApi("payssage"))!;
    const op = api.tags.flatMap((tag) => tag.operations).find((o) => o.id === "listOrganizationMembers")!;
    const router = createRouter({
      routeTree: createRootRoute({
        component: () => <OperationSection op={op} service="payssage" api={api} open active={false} query="" onToggle={() => {}} />,
      }),
      history: createMemoryHistory({ initialEntries: ["/"] }),
    });
    const { container } = render(() => <RouterProvider router={router} />);
    const view = within(container);

    fireEvent.click(await view.findByRole("tab", { name: /Try/ }));
    const send = await view.findByRole("button", { name: /Send/ });
    expect(send).toBeDisabled();
    expect(view.getByText("Set API_URL with the globe to send.")).toBeInTheDocument();

    fireEvent.input(view.getByLabelText(/organization_id/), { target: { value: "org_9" } });
    fireEvent.input(view.getByLabelText("Base URL"), { target: { value: "http://localhost:8080" } });
    await waitFor(() => expect(container.textContent).toContain("http://localhost:8080/organizations/org_9/members"));
    expect(view.getByRole("button", { name: /Send/ })).toBeEnabled();

    fireEvent.input(view.getByLabelText("Base URL"), { target: { value: "{{NOPE}}" } });
    await waitFor(() => expect(view.getByText(/\{\{NOPE\}\} isn't a variable yet/)).toBeInTheDocument());
  });
});

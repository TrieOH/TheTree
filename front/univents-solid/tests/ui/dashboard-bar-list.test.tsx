import { cleanup, render, screen } from "@solidjs/testing-library";
import { captureArtifact, expectNoDiagnostics } from "@solidjs/diagnostics";
import { DashboardBarList } from "@trieoh/ui-solid";
import { createSignal, flush } from "solid-js";
import { afterEach, expect, it } from "vitest";

afterEach(cleanup);

it("preserves dashboard rows across refetches and updates their values and order", async () => {
  const { artifact } = await captureArtifact(() => {
    const original = Array.from({ length: 5 }, (_, index) => ({ id: `edition-${index}`, label: `Edição ${index}`, value: index + 1 }));
    const [items, setItems] = createSignal(original);
    render(() => <DashboardBarList items={items()} />);
    flush();
    const rows = screen.getAllByRole("listitem");
    setItems(original.map((item) => ({ ...item })));
    flush();
    screen.getAllByRole("listitem").forEach((row, index) => expect(row).toBe(rows[index]));
    setItems([...original].reverse().map((item) => ({ ...item, label: `${item.label} atualizada`, value: item.value + 10 })));
    flush();
    expect(screen.getAllByRole("listitem")[0]).toBe(rows[4]);
    expect(screen.getByRole("meter", { name: "Edição 4 atualizada" })).toHaveAttribute("aria-valuenow", "15");
    cleanup();
  }, { scenario: "dashboard-edition-refetch" });
  expectNoDiagnostics(artifact);
});

import { cleanup, fireEvent, render, screen, waitFor } from "@solidjs/testing-library";
import { captureArtifact, expectNoDiagnostics } from "@solidjs/diagnostics";
import { PaginatedContainer } from "@trieoh/ui-solid";
import { For, createSignal, flush } from "solid-js";
import { afterEach, describe, expect, it, vi } from "vitest";

afterEach(cleanup);

describe("PaginatedContainer diagnostics", () => {
  it("mounts measured lists without untracked reactive reads", async () => {
    const { artifact } = await captureArtifact(
      () => {
        const [items, setItems] = createSignal([{ id: "a", name: "Alice" }]);
        render(() => (
          <PaginatedContainer
            items={items()}
            sortFields={[{ key: "name", label: "Nome" }]}
            renderItems={(slice) => (
              <For each={slice}>{(item) => <p>{item.name}</p>}</For>
            )}
          />
        ));
        flush();
        expect(screen.getByText("Alice")).toBeInTheDocument();
        setItems([
          { id: "a", name: "Alice" },
          { id: "b", name: "Bob" },
        ]);
        flush();
        cleanup();
      },
      { scenario: "paginated-list-mount", attribution: false },
    );
    expectNoDiagnostics(artifact);
  });
});

it("publishes a single settled search for server pagination", async () => {
  vi.useFakeTimers();
  try {
    const pageChange = vi.fn();
    const searchChange = vi.fn();
    const view = render(() => (
      <PaginatedContainer
        items={[{ name: "Página do servidor" }]}
        layout="custom"
        pagination={{
          page: 3,
          pageSize: 1,
          totalItems: 10,
          onPageChange: pageChange,
        }}
        filterValue=""
        onFilterChange={searchChange}
        renderItems={(items) => (
          <For each={items}>{(item) => <p>{item.name}</p>}</For>
        )}
      />
    ));
    const field = view.getByRole("searchbox");
    fireEvent.input(field, { target: { value: "Uni" } });
    await vi.advanceTimersByTimeAsync(200);
    fireEvent.input(field, { target: { value: "Univents" } });
    expect(field).toHaveValue("Univents");
    expect(searchChange).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(300);
    expect(searchChange).toHaveBeenCalledExactlyOnceWith("Univents");
    expect(pageChange).not.toHaveBeenCalled();
    expect(view.getByText("Página do servidor")).toBeInTheDocument();

    fireEvent.input(field, { target: { value: "Outro termo" } });
    fireEvent.input(field, { target: { value: "" } });
    expect(searchChange).toHaveBeenLastCalledWith("");
    await vi.advanceTimersByTimeAsync(300);
    expect(searchChange).toHaveBeenCalledTimes(2);
    view.unmount();
  } finally {
    vi.useRealTimers();
  }
});

it("reserves a cell for the create control in three measured grid rows", async () => {
  const getComputedStyle = window.getComputedStyle.bind(window);
  vi.stubGlobal("getComputedStyle", (element: Element, pseudo?: string) => {
    const style = getComputedStyle(element, pseudo);
    Object.defineProperty(style, "gridTemplateColumns", { value: "320px 320px 320px" });
    return style;
  });

  try {
    render(() => (
      <PaginatedContainer
        items={Array.from({ length: 9 }, (_, index) => index + 1)}
        layout="grid"
        maxRows={3}
        reservedGridSlots={1}
        renderItems={(slice) => (
          <>
            <button type="button">Novo evento</button>
            <For each={slice}>{(item) => <p>Evento {item}</p>}</For>
          </>
        )}
      />
    ));

    await waitFor(() => expect(screen.getByText("Evento 8")).toBeInTheDocument());
    expect(screen.queryByText("Evento 9")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Novo evento" })).toBeInTheDocument();
  } finally {
    vi.unstubAllGlobals();
  }
});

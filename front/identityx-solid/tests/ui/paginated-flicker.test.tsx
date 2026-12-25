import { cleanup, render, screen } from "@solidjs/testing-library";
import { PaginatedContainer } from "@trieoh/ui-solid";
import { createSignal, flush, For } from "solid-js";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

const ITEMS = Array.from({ length: 9 }, (_, i) => ({ id: `item-${i + 1}` }));

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(private readonly notify: () => void) {}
      // The browser reports the size once as soon as it starts observing.
      observe() {
        setTimeout(() => this.notify());
      }
      disconnect() {}
    },
  );
  // Like a browser: three columns, but only once the grid is in the page.
  const computed = window.getComputedStyle.bind(window);
  vi.spyOn(window, "getComputedStyle").mockImplementation((element) => {
    const style = computed(element);
    return new Proxy(style, {
      get: (target, key) =>
        key === "gridTemplateColumns"
          ? element.isConnected
            ? "200px 200px 200px"
            : "none"
          : Reflect.get(target, key),
    });
  });
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

it("draws the first page once, already with the right number of columns", async () => {
  const draw = vi.fn();
  const [items, setItems] = createSignal(ITEMS);
  render(() => (
    <PaginatedContainer
      layout="grid"
      maxRows={2}
      items={items()}
      renderItems={(page) => {
        draw(page.length);
        return <For each={page}>{(item) => <article>{item.id}</article>}</For>;
      }}
    />
  ));
  await vi.advanceTimersByTimeAsync(500);

  const first = screen.getByText("item-1");
  expect(draw.mock.calls).toEqual([[6]]);

  // The same data arriving again, like after a background refresh.
  setItems([...ITEMS]);
  flush();
  expect(screen.getByText("item-1")).toBe(first);
  expect(draw).toHaveBeenCalledTimes(1);
});

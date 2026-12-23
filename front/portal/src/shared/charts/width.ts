import { createSignal, onSettled, type Accessor } from "solid-js";

/**
 * The width a chart really has, so it draws in real pixels and its text keeps
 * its size on a phone instead of shrinking with the picture.
 */
export function createWidth(initial = 640): { ref: (element: Element) => void; width: Accessor<number> } {
  const [width, setWidth] = createSignal(initial, { name: "chart-width" });
  let element: Element | undefined;
  onSettled(() => {
    if (!element || typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(([entry]) => setWidth(Math.max(1, Math.round(entry.contentRect.width))));
    observer.observe(element);
    return () => observer.disconnect();
  });
  return {
    ref: (el) => {
      element = el;
    },
    width,
  };
}

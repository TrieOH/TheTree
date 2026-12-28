import { createSignal, onSettled } from "solid-js";
export function useCoinMotion() {
  const reduced = matchMedia("(prefers-reduced-motion: reduce)");
  const [paused, setPaused] = createSignal(reduced.matches, { name: "paused" });
  onSettled(() => {
    const sync = () => setPaused(reduced.matches);
    reduced.addEventListener("change", sync);
    return () => reduced.removeEventListener("change", sync);
  });
  return { paused, toggle: () => setPaused((v) => !v) };
}

import { createSignal, onSettled } from "solid-js";
import { applyTheme, readTheme } from "./theme-preference";

export function useTheme() {
  const root = document.documentElement;
  const system = matchMedia("(prefers-color-scheme: dark)");
  const [light, setLight] = createSignal(root.classList.contains("light"), {
    name: "lightTheme",
  });
  function apply(enabled: boolean) {
    applyTheme(enabled ? "light" : "dark");
    setLight(enabled);
  }
  function sync() {
    apply(readTheme() === "light");
  }

  onSettled(() => {
    system.addEventListener("change", sync);
    window.addEventListener("storage", sync);
    return () => {
      system.removeEventListener("change", sync);
      window.removeEventListener("storage", sync);
    };
  });
  function toggle() {
    const next = !light();
    apply(next);
    try {
      localStorage.setItem("theme", next ? "light" : "dark");
    } catch {
      // Keep the selected theme for this page if storage is unavailable.
    }
  }
  return { light, toggle };
}

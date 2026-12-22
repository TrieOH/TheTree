import {
  createComponent,
  createContext,
  createEffect,
  createSignal,
  onSettled,
  useContext,
  type Accessor,
  type ParentProps,
} from "solid-js";

export type ThemeMode = "light" | "dark" | "system";

export interface ThemeContextValue {
  theme: Accessor<ThemeMode>;
  setTheme: (nextTheme: ThemeMode) => void;
  isDark: Accessor<boolean>;
}

/** Same key next-themes used in the React app, so the choice carries over. */
export const THEME_STORAGE_KEY = "theme";

/**
 * Runs in <head> before first paint (see Document.tsx). Mirrors
 * applyDOMTheme: `data-theme` on <html> is what App.css keys the palette on.
 */
export const THEME_BOOTSTRAP = `(function(){try{var t=localStorage.getItem("${THEME_STORAGE_KEY}");var d=t==="dark"||(t!=="light"&&matchMedia("(prefers-color-scheme: dark)").matches);var r=document.documentElement;r.dataset.theme=d?"dark":"light";r.style.colorScheme=d?"dark":"light"}catch(e){}})()`;

const ThemeContext = createContext<ThemeContextValue>();

const isThemeMode = (value: unknown): value is ThemeMode =>
  value === "light" || value === "dark" || value === "system";

function readStoredTheme(): ThemeMode {
  try {
    const stored = window.localStorage.getItem(THEME_STORAGE_KEY);
    if (isThemeMode(stored)) return stored;
  } catch {
    // Storage can be blocked (sandboxed iframe, privacy mode).
  }
  return "system";
}

function systemPrefersDark(): boolean {
  return (
    typeof window.matchMedia === "function" &&
    window.matchMedia("(prefers-color-scheme: dark)").matches
  );
}

function applyDOMTheme(isDark: boolean) {
  const root = document.documentElement;
  root.dataset.theme = isDark ? "dark" : "light";
  root.style.colorScheme = isDark ? "dark" : "light";
}

export function ThemeProvider(props: ParentProps) {
  const [theme, setThemeSignal] = createSignal<ThemeMode>(readStoredTheme());
  const [systemDark, setSystemDark] = createSignal(systemPrefersDark());

  const isDark = () => {
    const current = theme();
    if (current === "dark") return true;
    if (current === "light") return false;
    return systemDark();
  };

  createEffect(isDark, (dark) => applyDOMTheme(dark));

  const setTheme = (nextTheme: ThemeMode) => {
    if (nextTheme !== theme()) setThemeSignal(nextTheme);
    try {
      window.localStorage.setItem(THEME_STORAGE_KEY, nextTheme);
    } catch {
      // Storage access may be restricted.
    }
  };

  onSettled(() => {
    // Other tabs changing the theme.
    const handleStorage = (event: StorageEvent) => {
      if (event.key === THEME_STORAGE_KEY && isThemeMode(event.newValue)) {
        setThemeSignal(event.newValue);
      }
    };
    window.addEventListener("storage", handleStorage);

    // The OS switching between light and dark.
    const media =
      typeof window.matchMedia === "function"
        ? window.matchMedia("(prefers-color-scheme: dark)")
        : undefined;
    const handleMedia = (event: MediaQueryListEvent) => setSystemDark(event.matches);
    media?.addEventListener("change", handleMedia);

    return () => {
      window.removeEventListener("storage", handleStorage);
      media?.removeEventListener("change", handleMedia);
    };
  });

  const value: ThemeContextValue = { theme, setTheme, isDark };

  return createComponent(ThemeContext, {
    value,
    get children() {
      return props.children;
    },
  });
}

export function useTheme() {
  const context = useContext(ThemeContext);
  if (!context) throw new Error("useTheme must be used inside <ThemeProvider>");
  return context;
}

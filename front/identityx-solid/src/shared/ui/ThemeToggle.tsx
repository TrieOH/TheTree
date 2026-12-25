import { Button, withoutTransitions } from "@trieoh/ui-solid";
import Sun from "~icons/lucide/sun";
import Moon from "~icons/lucide/moon";

function toggleTheme() {
  const root = document.documentElement;
  const next = root.dataset.theme === "light" ? "dark" : "light";
  withoutTransitions(() => {
    root.dataset.theme = next;
  });
  try {
    localStorage.setItem("identityx-theme", next);
  } catch {
    // Keep the current page usable when storage is disabled.
  }
}

export function ThemeToggle(props: { label: string }) {
  return (
    <Button variant="ghost" size="icon" class="shrink-0 rounded-full text-muted-foreground"
      aria-label={props.label} title={props.label} onClick={toggleTheme}>
      <Moon class="hidden light:block" width={18} height={18} />
      <Sun class="light:hidden" width={18} height={18} />
    </Button>
  );
}

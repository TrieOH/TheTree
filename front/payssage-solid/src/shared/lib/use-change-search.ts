import { useNavigate } from "@tanstack/solid-router";

/** Changes the filters of the page in the URL, with no step to go back to. */
export function useChangeSearch<T extends object>(search: () => T) {
  const navigate = useNavigate();
  return (next: Partial<T>) =>
    void navigate({
      to: ".",
      search: { ...search(), ...next },
      replace: true,
      resetScroll: false,
    });
}

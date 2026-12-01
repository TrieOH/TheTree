// Reads a CSS color variable from :root and calls back whenever the theme
// changes (data-theme or class on :root, or the system color scheme).
export const watchCssColor = (
  name: string,
  onChange: (color: string) => void,
): (() => void) => {
  const root = document.documentElement;
  const read = () =>
    onChange(getComputedStyle(root).getPropertyValue(name).trim());

  const observer = new MutationObserver(read);
  observer.observe(root, {
    attributes: true,
    attributeFilter: ["data-theme", "class"],
  });
  const scheme = window.matchMedia("(prefers-color-scheme: dark)");
  scheme.addEventListener("change", read);
  read();

  return () => {
    observer.disconnect();
    scheme.removeEventListener("change", read);
  };
};

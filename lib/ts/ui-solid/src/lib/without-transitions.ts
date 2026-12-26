/**
 * Runs a page-wide restyle, like a theme change, with CSS transitions off.
 * Otherwise every control with a colour transition lags behind the rest of the
 * page, and stays unreadable for as long as the browser holds animations back.
 */
export function withoutTransitions(restyle: () => void): void {
  const root = document.documentElement;
  root.toggleAttribute("data-no-transitions", true);
  restyle();
  // Reading the layout applies the new styles before transitions come back.
  void root.offsetHeight;
  root.removeAttribute("data-no-transitions");
}

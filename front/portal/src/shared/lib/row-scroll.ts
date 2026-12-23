/** Scrolls a sideways row so the chosen item sits in its middle, without moving the page. */
export function centerIn(row: HTMLElement | undefined, selector: string): void {
  const chosen = row?.querySelector<HTMLElement>(selector);
  if (row && chosen) row.scrollLeft = chosen.offsetLeft - (row.clientWidth - chosen.offsetWidth) / 2;
}

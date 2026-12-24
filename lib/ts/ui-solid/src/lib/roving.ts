import { onCleanup } from "solid-js";

/**
 * Arrow/Home/End focus movement plus type-ahead over the items matching
 * `selector` inside the element the handler is attached to. Items match
 * type-ahead on their `data-label`.
 */
export function createRovingKeyboard(selector: string) {
  let search = "",
    timer: ReturnType<typeof setTimeout> | undefined;
  onCleanup(() => clearTimeout(timer));
  return (event: KeyboardEvent) => {
    const root = event.currentTarget as HTMLElement;
    const items = [...root.querySelectorAll<HTMLElement>(selector)];
    const index = items.indexOf(document.activeElement as HTMLElement);
    let next: number | undefined;
    if (event.key === "ArrowDown") next = (index + 1) % items.length;
    if (event.key === "ArrowUp")
      next = (index - 1 + items.length) % items.length;
    if (event.key === "Home") next = 0;
    if (event.key === "End") next = items.length - 1;
    if (
      event.key.length === 1 &&
      !event.ctrlKey &&
      !event.metaKey &&
      event.key !== " "
    ) {
      clearTimeout(timer);
      search += event.key.toLocaleLowerCase();
      next = items.findIndex((item) =>
        item.dataset.label?.toLocaleLowerCase().startsWith(search),
      );
      timer = setTimeout(() => {
        search = "";
      }, 500);
    }
    if (next !== undefined && next >= 0 && items[next]) {
      event.preventDefault();
      items[next].focus();
    }
  };
}

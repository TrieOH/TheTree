import { onCleanup } from "solid-js";

/** Listens until the owner is disposed. */
export function listen(
  target: EventTarget | undefined,
  event: string,
  handler: () => void,
) {
  target?.addEventListener(event, handler);
  onCleanup(() => target?.removeEventListener(event, handler));
}

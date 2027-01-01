import { createSignal, onCleanup } from "solid-js";
import { move, type Block } from "../model/dashboard";

export function useBlockDrag(
  order: () => Block[],
  arrange: (layout: Block[]) => void,
) {
  const [source, setSource] = createSignal<Block>();
  const [target, setTarget] = createSignal<Block>();
  const [point, setPoint] = createSignal({ x: 0, y: 0 });
  let stop = () => {};
  onCleanup(() => stop());

  function start(event: PointerEvent, id: Block) {
    if (
      event.button !== 0 ||
      !event.isPrimary ||
      !(event.currentTarget instanceof HTMLElement)
    )
      return;
    const handle = event.currentTarget;
    const grid = handle.closest("[data-board]");
    if (!grid) return;
    stop();
    handle.setPointerCapture(event.pointerId);
    const cards = Array.from(
      grid.querySelectorAll<HTMLElement>("[data-block]"),
    );
    let frame = 0;
    let active = false;
    let destination: Block | undefined;
    function update(x: number, y: number) {
      setPoint({ x, y });
      const card = document
        .elementFromPoint(x, y)
        ?.closest<HTMLElement>("[data-block]");
      destination =
        card && cards.includes(card)
          ? order().find((item) => item === card.dataset.block)
          : undefined;
      setTarget(destination);
    }
    function scrollEdge() {
      const { x, y } = point();
      const speed = y < 76 ? -10 : y > innerHeight - 64 ? 10 : 0;
      if (speed) {
        const previous = window.scrollY;
        window.scrollBy({ top: speed, behavior: "instant" });
        if (window.scrollY !== previous) update(x, y);
      }
      frame = requestAnimationFrame(scrollEdge);
    }
    function track(e: PointerEvent) {
      if (e.pointerId !== event.pointerId) return;
      if (
        !active &&
        Math.hypot(e.clientX - event.clientX, e.clientY - event.clientY) < 5
      )
        return;
      if (!active) frame = requestAnimationFrame(scrollEdge);
      active = true;
      setSource(id);
      update(e.clientX, e.clientY);
    }
    function finish(e: PointerEvent) {
      if (e.pointerId !== event.pointerId) return;
      if (active) update(e.clientX, e.clientY);
      const index = destination ? order().indexOf(destination) : -1;
      cancel();
      if (index < 0 || index === order().indexOf(id)) return;
      const before = cards.map((card) => card.getBoundingClientRect());
      arrange(move(order(), id, index));
      if (matchMedia("(prefers-reduced-motion: reduce)").matches) return;
      frame = requestAnimationFrame(() =>
        cards.forEach((card, i) => {
          const rect = card.getBoundingClientRect();
          const x = before[i].left - rect.left,
            y = before[i].top - rect.top;
          if (x || y)
            card.animate(
              [
                { transform: `translate(${x}px,${y}px)` },
                { transform: "none" },
              ],
              { duration: 230, easing: "cubic-bezier(.2,.8,.2,1)" },
            );
        }),
      );
    }
    function escape(e: KeyboardEvent) {
      if (e.key === "Escape") cancel();
    }
    function cancel() {
      cancelAnimationFrame(frame);
      handle.removeEventListener("pointermove", track);
      handle.removeEventListener("pointerup", finish);
      handle.removeEventListener("lostpointercapture", cancel);
      window.removeEventListener("keydown", escape);
      window.removeEventListener("blur", cancel);
      if (handle.hasPointerCapture(event.pointerId))
        handle.releasePointerCapture(event.pointerId);
      setSource(undefined);
      setTarget(undefined);
    }
    stop = cancel;
    handle.addEventListener("pointermove", track);
    handle.addEventListener("pointerup", finish);
    handle.addEventListener("lostpointercapture", cancel);
    window.addEventListener("keydown", escape);
    window.addEventListener("blur", cancel);
  }
  return { source, target, point, start };
}

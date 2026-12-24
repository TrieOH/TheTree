import { createSignal, onSettled, type Accessor } from "solid-js";

export interface Reader {
  /** The part being read, by its `data-part`. */
  part: Accessor<string | null>;
  /** Goes on the element that holds the parts. */
  ref: (element: Element) => void;
}

/**
 * Reading a chart with a mouse or a finger. Every part has a `data-part`.
 *
 * A mouse reads what it's over, and nothing once it leaves. A finger has no
 * hover: tapping a part reads it, sliding moves along the chart, and what was
 * read stays when the finger lifts, and while other charts are read. Tapping an
 * empty spot lets it go. `alone` also lets it go when another chart is tapped,
 * for one that shows what it reads over the page.
 *
 * A part that opens something can also have `data-tap-first`: the first tap
 * reads it and the second one opens it.
 */
export function createReader(name: string, { alone = false } = {}): Reader {
  const [part, setPart] = createSignal<string | null>(null, { name });
  // Plain copies: a tap's click reads them in the same breath they're written.
  let current: string | null = null;
  let before: string | null = null;
  let touching = false;
  let root: Element | undefined;

  const read = (next: string | null) => {
    current = next;
    setPart(next);
  };
  const partOf = (element: Element | null | undefined) => {
    const found = element?.closest("[data-part]");
    return found && root?.contains(found) ? found.getAttribute("data-part") : null;
  };
  // A finger's events all go to where it landed, so look under it instead.
  const under = (event: PointerEvent) => partOf(document.elementFromPoint(event.clientX, event.clientY));

  const onDown = (event: PointerEvent) => {
    touching = event.pointerType !== "mouse";
    if (!touching) return;
    before = current;
    read(under(event) ?? current);
  };
  const onMove = (event: PointerEvent) => {
    const next = event.pointerType === "mouse" ? partOf(event.target as Element) : under(event);
    if (next !== null && next !== current) read(next);
  };
  // A finger sends one too, right before it lands: that isn't reading yet.
  const onOver = (event: PointerEvent) => {
    if (event.pointerType === "mouse") onMove(event);
  };
  const onLeave = (event: PointerEvent) => {
    if (event.pointerType === "mouse") read(null);
  };
  // The finger was only scrolling the page past the chart.
  const onCancel = () => read(before);
  const onClick = (event: MouseEvent) => {
    const opens = (event.target as Element).closest("[data-tap-first]");
    if (touching && opens && partOf(opens) !== before) {
      event.preventDefault();
      event.stopPropagation();
    }
    touching = false;
  };
  const onFocus = (event: FocusEvent) => {
    const next = partOf(event.target as Element);
    if (next !== null && !touching) read(next);
  };

  onSettled(() => {
    const onElsewhere = (event: MouseEvent) => {
      const target = event.target as Element;
      if (current === null || root?.contains(target) || target.closest("[data-keep-reading]")) return;
      if (alone || !target.closest("[data-chart]")) read(null);
    };
    document.addEventListener("click", onElsewhere);
    return () => document.removeEventListener("click", onElsewhere);
  });

  return {
    part,
    ref: (element) => {
      root = element;
      element.setAttribute("data-chart", "");
      const { style } = element as HTMLElement;
      // Up and down still scrolls the page; sideways is ours.
      style.touchAction = "pan-y";
      style.setProperty("-webkit-touch-callout", "none");
      style.userSelect = "none";
      const listen = element.addEventListener.bind(element) as HTMLElement["addEventListener"];
      listen("pointerdown", onDown);
      listen("pointermove", onMove);
      listen("pointerover", onOver);
      listen("pointerleave", onLeave);
      listen("pointercancel", onCancel);
      listen("focusin", onFocus);
      listen("click", onClick, true);
    },
  };
}

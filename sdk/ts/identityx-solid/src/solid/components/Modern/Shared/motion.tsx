import type { JSX } from "@solidjs/web";
import {
  createEffect,
  createSignal,
  onCleanup,
  onSettled,
  untrack,
  type ParentProps,
} from "solid-js";

const reduced = () =>
  typeof matchMedia === "function" && matchMedia("(prefers-reduced-motion: reduce)").matches;

const EXIT_MS = 90;
const ENTER_MS = 140;
const HEIGHT_MS = 180;
const EASE = "cubic-bezier(0.2, 0, 0, 1)";

/**
 * Quick fade-out, swap, fade-in without overlapping views or flicker.
 */
export function ViewTransition<T>(props: {
  value: T;
  children: (value: T) => JSX.Element;
  class?: string;
}) {
  const [displayed, setDisplayed] = createSignal({ value: untrack(() => props.value) });
  let el: HTMLDivElement | undefined;
  let anim: Animation | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let seq = 0;

  const stop = () => {
    clearTimeout(timer);
    anim?.cancel();
    anim = undefined;
  };

  onCleanup(() => { seq++; stop(); });

  createEffect(
    () => props.value,
    (next) => {
      const id = ++seq;
      stop();
      if (Object.is(next, untrack(displayed).value)) return;

      if (untrack(reduced) || !el || !el.animate) {
        setDisplayed({ value: next });
        return;
      }

      anim = el.animate([{ opacity: 1 }, { opacity: 0 }], {
        duration: EXIT_MS,
        easing: "ease-out",
        fill: "forwards",
      });

      const enter = () => {
        if (id !== seq) return;
        setDisplayed({ value: next });
        // Swap happens while hidden at opacity 0, then fade the new view in on the next frame.
        requestAnimationFrame(() => {
          if (id !== seq || !el) return;
          anim?.cancel();
          anim = el.animate(
            [
              { opacity: 0, transform: "translateY(3px)" },
              { opacity: 1, transform: "none" },
            ],
            { duration: ENTER_MS, easing: EASE },
          );
        });
      };

      timer = setTimeout(enter, EXIT_MS);
    },
  );

  return (
    <div ref={(node) => (el = node)} class={props.class}>
      {props.children(displayed().value)}
    </div>
  );
}

/**
 * Animates its own height to follow the content, so swapping views or steps
 * does not make the page jump. The clip margin keeps focus rings visible.
 */
export function AnimatedHeight(props: ParentProps<{ class?: string }>) {
  const [height, setHeight] = createSignal<number>();
  let inner: HTMLDivElement | undefined;
  let observer: ResizeObserver | undefined;
  onSettled(() => {
    if (!inner || typeof ResizeObserver === "undefined") return;
    setHeight(inner.offsetHeight);
    observer = new ResizeObserver(() => inner && setHeight(inner.offsetHeight));
    observer.observe(inner);
  });
  onCleanup(() => observer?.disconnect());
  return (
    <div
      class={props.class}
      style={{
        height: height() === undefined ? undefined : `${height()}px`,
        transition: reduced() ? undefined : `height ${HEIGHT_MS}ms ${EASE}`,
        overflow: "clip",
        "overflow-clip-margin": "12px",
      }}
    >
      <div ref={(node) => (inner = node)} style={{ display: "flow-root" }}>
        {props.children}
      </div>
    </div>
  );
}

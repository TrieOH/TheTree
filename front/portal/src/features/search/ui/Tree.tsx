import { cn } from "@trieoh/ui-solid";
import { For, Show, createEffect, createMemo, createSignal, onSettled } from "solid-js";
import { keepInReach, type Extent, type Offset } from "@/shared/charts/pan";
import { draw, type Measure } from "../layout";
import { levelsOf, type TrieNode } from "../trie";

const VIEW = 510;
/** Moving less than this is a click, not a drag. */
const DRAG = 4;
/** Between two dots of the paper. */
const DOTS = 22;

const FONT: Record<Parameters<Measure>[1], { font: string; squeeze: number }> = {
  // The letter-spacing of each, as a share of its width.
  root: { font: '700 25px "Space Grotesk"', squeeze: 0.95 },
  word: { font: '600 16.5px "Space Grotesk"', squeeze: 0.98 },
  more: { font: "500 13.5px Geist", squeeze: 1 },
  count: { font: "400 11px Geist", squeeze: 1 },
};

let canvas: CanvasRenderingContext2D | null | undefined;
const measure: Measure = (text, role) => {
  canvas ??= document.createElement("canvas").getContext("2d");
  if (!canvas) return text.length * 9;
  canvas.font = FONT[role].font;
  return canvas.measureText(text).width * FONT[role].squeeze;
};

/**
 * The tree of words, growing to the right on dotted paper. It centers itself on
 * the level being read, and the paper can be dragged or scrolled any way to
 * look back at where it came from.
 */
export function Tree(props: {
  levels: ReturnType<typeof levelsOf>;
  path: readonly string[];
  cursor: number;
  onPick: (depth: number, at: number) => void;
}) {
  const drawing = createMemo(() => draw(props.levels, props.path, measure), { name: "search-drawing" });
  const open = (depth: number, id: string) => props.path[depth] === id;
  const under = (depth: number, at: number) => depth === props.path.length && at === props.cursor;

  // Where the paper is: following the reading, until someone moves it.
  const [moved, setMoved] = createSignal<Offset | null>(null, { name: "tree-moved" });
  const [dragging, setDragging] = createSignal(false, { name: "tree-dragging" });
  const following = (): Offset => ({ x: Math.min(0, VIEW - 12 - drawing().focus.right), y: -drawing().focus.y });
  const at = () => moved() ?? following();
  const extent = (): Extent => {
    const { nodes, root } = drawing();
    return {
      left: root.x,
      right: Math.max(root.x + root.width, ...nodes.map((node) => node.x + node.width)),
      top: Math.min(0, ...nodes.map((node) => node.y)),
      bottom: Math.max(0, ...nodes.map((node) => node.y)),
    };
  };
  const move = (from: Offset, dx: number, dy: number) => setMoved(keepInReach({ x: from.x + dx, y: from.y + dy }, extent(), VIEW));
  // Any step in the tree brings it back to what's being read.
  createEffect(
    () => [props.path, props.cursor] as const,
    () => {
      setMoved(null);
    },
  );

  let paper: HTMLDivElement | undefined;
  let grab: { id: number; x: number; y: number; from: Offset } | null = null;
  /** Plain, not a signal: the click that ends a drag reads it right away. */
  let dragged = false;
  const onDown = (event: PointerEvent) => {
    dragged = false;
    if (event.button === 0) grab = { id: event.pointerId, x: event.clientX, y: event.clientY, from: at() };
  };
  const onMove = (event: PointerEvent) => {
    if (grab?.id !== event.pointerId) return;
    const [dx, dy] = [event.clientX - grab.x, event.clientY - grab.y];
    if (!dragged) {
      if (Math.hypot(dx, dy) < DRAG) return;
      // Only now, so a plain click still reaches the word under it.
      paper?.setPointerCapture(event.pointerId);
      dragged = true;
      setDragging(true);
    }
    move(grab.from, dx, dy);
  };
  const onUp = () => {
    grab = null;
    setDragging(false);
  };
  onSettled(() => {
    // By hand, to keep a sideways swipe from going back a page.
    const onWheel = (event: WheelEvent) => {
      event.preventDefault();
      move(at(), -event.deltaX, -event.deltaY);
    };
    const onClick = (event: MouseEvent) => {
      // The one that ends a drag shouldn't open the word it ends on.
      if (dragged) event.stopPropagation();
      dragged = false;
    };
    paper?.addEventListener("wheel", onWheel, { passive: false });
    paper?.addEventListener("click", onClick, true);
    return () => {
      paper?.removeEventListener("wheel", onWheel);
      paper?.removeEventListener("click", onClick, true);
    };
  });

  const still = () => (moved() ? "" : "duration-150 ease-out motion-reduce:transition-none");
  return (
    <div
      ref={(element) => {
        paper = element;
      }}
      onPointerDown={onDown}
      onPointerMove={onMove}
      onPointerUp={onUp}
      onPointerCancel={onUp}
      class={cn("relative h-full touch-none select-none overflow-hidden", dragging() ? "cursor-grabbing" : "cursor-grab", !moved() && "transition-[background-position]", still())}
      style={{
        "background-image": "radial-gradient(circle, var(--dots) 1px, transparent 1.4px)",
        "background-size": `${DOTS}px ${DOTS}px`,
        "background-position": `${at().x}px calc(50% + ${at().y}px)`,
      }}
    >
      <div
        class={cn("absolute left-0 top-1/2", !moved() && "transition-transform", still())}
        style={{ transform: `translate(${at().x}px, ${at().y}px)` }}
      >
        <svg class="absolute left-0 top-0 overflow-visible" width="1" height="1" fill="none" stroke-width="1.4" aria-hidden="true">
          <For each={drawing().nodes} keyed={(node) => node.key}>
            {(node) => {
              const lit = () => open(node().depth, node().node.id) || under(node().depth, node().at);
              return <path d={node().path} stroke={lit() ? "var(--accent)" : "var(--border)"} stroke-width={lit() ? 2 : undefined} />;
            }}
          </For>
        </svg>
        <span
          class="absolute -top-[17px] whitespace-nowrap font-heading text-[25px] font-bold leading-[34px] tracking-[-0.05em] text-accent"
          style={{ left: `${drawing().root.x}px` }}
        >
          {drawing().root.label}
        </span>
        <For each={drawing().nodes} keyed={(node) => node.key}>
          {(node) => {
            const chosen = () => open(node().depth, node().node.id);
            const current = () => under(node().depth, node().at);
            const passed = () => props.path.length > node().depth && !chosen();
            return (
              <button
                type="button"
                tabindex="-1"
                aria-expanded={chosen() ? "true" : "false"}
                onClick={() => props.onPick(node().depth, node().at)}
                class={cn(
                  // Solid, so the dots don't run through the words.
                  "group absolute rounded-md bg-background text-left",
                  node().node.entry
                    ? "h-[38px] px-2 leading-tight hover:bg-card"
                    : node().node.page !== undefined
                      ? "whitespace-nowrap px-2 text-[13.5px] font-medium leading-7 text-muted-foreground hover:bg-muted"
                      : "whitespace-nowrap px-2 font-heading text-[16.5px] font-semibold leading-7 tracking-[-0.03em] hover:bg-muted",
                  (chosen() || current()) && (node().node.entry ? "bg-foreground text-background hover:bg-foreground" : "bg-muted"),
                )}
                style={{
                  left: `${node().x}px`,
                  top: `${node().y - (node().node.entry ? 19 : 14)}px`,
                  width: node().node.entry ? `${node().width}px` : undefined,
                }}
              >
                <span class={cn("block transition-opacity", passed() && "opacity-45 group-hover:opacity-100")}>
                  <NodeText node={node().node} />
                </span>
              </button>
            );
          }}
        </For>
      </div>
    </div>
  );
}

export function NodeText(props: { node: TrieNode }) {
  return (
    <Show
      when={props.node.entry}
      fallback={
        <>
          <span class="text-accent">{props.node.label.slice(0, props.node.typed ?? 0)}</span>
          {props.node.label.slice(props.node.typed ?? 0)}
          <Show when={props.node.count}>
            <sup class="ml-1 align-[4px] font-sans text-[11px] font-normal leading-none tracking-normal tabular-nums text-muted-foreground">{props.node.count}</sup>
          </Show>
        </>
      }
    >
      {(entry) => (
        <>
          <span class="block truncate text-[13.5px]">{entry().label}</span>
          <small class="block truncate text-[11.8px] opacity-65">{entry().sub}</small>
        </>
      )}
    </Show>
  );
}

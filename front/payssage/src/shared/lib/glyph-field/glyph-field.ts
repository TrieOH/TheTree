// A field of currency glyphs drawn on a canvas. Glyphs near the pointer turn
// to the accent color, a click or tap sends out a ripple, and touch follows
// the finger while it's down. No framework code, so React and Solid wrap the
// same engine.

export interface GlyphFieldOptions {
  color?: string;
  accentColor?: string;
  glyphs?: string;
  cellSize?: number;
  fontSize?: number;
  pointerRadius?: number;
  // Pixels per second the ripple ring grows.
  rippleSpeed?: number;
  rippleWidth?: number;
  // How much heat is left after one 60 fps frame.
  fade?: number;
}

export interface GlyphFieldHandle {
  update: (options: GlyphFieldOptions) => void;
  destroy: () => void;
}

type Ripple = { x: number; y: number; r: number };

const defaults: Required<GlyphFieldOptions> = {
  color: "#141414",
  accentColor: "#e8830c",
  glyphs: "$€£¥₿R₹₩",
  cellSize: 20,
  fontSize: 13,
  pointerRadius: 75,
  rippleSpeed: 1080,
  rippleWidth: 24,
  fade: 0.884,
};

const TAP_SLOP = 8;
const HOT = 0.3;

export function createGlyphField(
  canvas: HTMLCanvasElement,
  options: GlyphFieldOptions = {},
): GlyphFieldHandle {
  const ctx = canvas.getContext("2d");
  if (!ctx) return { update: () => {}, destroy: () => {} };

  let o = { ...defaults, ...options };
  const glyphs = () => Array.from(o.glyphs);
  const pick = () => {
    const g = glyphs();
    return g[Math.floor(Math.random() * g.length)];
  };

  const reduceMotion = window.matchMedia(
    "(prefers-reduced-motion: reduce)",
  ).matches;
  const canHover = window.matchMedia(
    "(hover: hover) and (pointer: fine)",
  ).matches;

  let w = 0;
  let h = 0;
  let cols = 0;
  let rows = 0;
  let maxR = 1;
  let grid: string[] = [];
  let heat = new Float32Array(0);
  let px = Number.NEGATIVE_INFINITY;
  let py = Number.NEGATIVE_INFINITY;
  let down: { x: number; y: number; moved: boolean } | null = null;
  let ripples: Ripple[] = [];
  let visible = true;
  let frame = 0;
  let last = 0;

  const resize = () => {
    const dpr = window.devicePixelRatio || 1;
    w = canvas.clientWidth;
    h = canvas.clientHeight;
    canvas.width = Math.round(w * dpr);
    canvas.height = Math.round(h * dpr);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    cols = Math.ceil(w / o.cellSize);
    rows = Math.ceil(h / o.cellSize);
    maxR = Math.hypot(w, h) || 1;
    const g = glyphs();
    grid = Array.from({ length: cols * rows }, (_, i) => g[(i * 7) % g.length]);
    heat = new Float32Array(cols * rows);
  };

  const local = (clientX: number, clientY: number) => {
    const rect = canvas.getBoundingClientRect();
    const x = clientX - rect.left;
    const y = clientY - rect.top;
    return { x, y, inside: x >= 0 && y >= 0 && x <= w && y <= h };
  };
  const clear = () => {
    px = Number.NEGATIVE_INFINITY;
    py = Number.NEGATIVE_INFINITY;
  };

  // Touch goes through touch events rather than pointer events: the browser
  // cancels pointer events once it starts scrolling, but touchmove keeps
  // firing, so the glow follows the finger and the page still scrolls.
  const onTouchStart = (e: TouchEvent) => {
    const t = e.touches[0];
    const p = local(t.clientX, t.clientY);
    if (!p.inside) return;
    down = { x: p.x, y: p.y, moved: false };
    px = p.x;
    py = p.y;
  };
  const onTouchMove = (e: TouchEvent) => {
    if (!down) return;
    const t = e.touches[0];
    const p = local(t.clientX, t.clientY);
    px = p.x;
    py = p.y;
    if (Math.hypot(p.x - down.x, p.y - down.y) > TAP_SLOP) down.moved = true;
  };
  const onTouchEnd = () => {
    if (down && !down.moved) ripples.push({ x: down.x, y: down.y, r: 0 });
    down = null;
    clear();
  };

  // A mouse glows on hover; a click is a ripple when it didn't drag.
  const isMouse = (e: PointerEvent) => e.pointerType === "mouse" && canHover;
  const onPointerMove = (e: PointerEvent) => {
    if (!isMouse(e)) return;
    const p = local(e.clientX, e.clientY);
    if (!p.inside && !down) return clear();
    px = p.x;
    py = p.y;
    if (down && Math.hypot(p.x - down.x, p.y - down.y) > TAP_SLOP)
      down.moved = true;
  };
  const onPointerDown = (e: PointerEvent) => {
    if (!isMouse(e)) return;
    const p = local(e.clientX, e.clientY);
    if (p.inside) down = { x: p.x, y: p.y, moved: false };
  };
  const onPointerUp = (e: PointerEvent) => {
    if (!isMouse(e)) return;
    if (down && !down.moved) ripples.push({ x: down.x, y: down.y, r: 0 });
    down = null;
  };
  const onMouseLeave = () => {
    if (!down) clear();
  };

  const draw = (now: number) => {
    const dt = last ? Math.min((now - last) / 1000, 0.1) : 1 / 60;
    last = now;
    const t = reduceMotion ? 0 : now / 1000;
    const decay = o.fade ** (dt * 60);
    const swaps = reduceMotion ? 0 : 0.09 * dt;

    for (const r of ripples) r.r += o.rippleSpeed * dt;
    ripples = ripples.filter((r) => r.r < maxR);

    ctx.clearRect(0, 0, w, h);
    ctx.font = `${o.fontSize}px ui-monospace, monospace`;
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";

    const cs = o.cellSize;
    const half = cs / 2;
    for (let r = 0; r < rows; r++) {
      for (let c = 0; c < cols; c++) {
        const i = r * cols + c;
        const cx = c * cs + half;
        const cy = r * cs + half;

        const d = Math.hypot(cx - px, cy - py);
        if (d < o.pointerRadius) {
          heat[i] = Math.max(heat[i], 1 - d / o.pointerRadius);
          if (Math.random() < 4.8 * dt) grid[i] = pick();
        }
        for (const p of ripples) {
          const k = Math.abs(Math.hypot(cx - p.x, cy - p.y) - p.r);
          if (k >= o.rippleWidth) continue;
          const s = (1 - k / o.rippleWidth) * (1 - p.r / maxR) * 1.1;
          if (s > heat[i]) {
            heat[i] = s;
            grid[i] = pick();
          }
        }
        heat[i] *= decay;
        if (Math.random() < swaps) grid[i] = pick();

        const hh = heat[i];
        if (hh > HOT) {
          ctx.fillStyle = o.accentColor;
          ctx.globalAlpha = Math.min(1, hh * 1.15);
        } else {
          const v =
            Math.sin((c + r * 0.6) * 0.3 - t * 1.1) *
            Math.sin(r * 0.25 + t * 0.3);
          ctx.fillStyle = o.color;
          ctx.globalAlpha = 0.05 + Math.max(0, v) * 0.07 + hh * 0.3;
        }
        ctx.fillText(grid[i], cx, cy);
      }
    }
    ctx.globalAlpha = 1;
  };

  const loop = (now: number) => {
    draw(now);
    frame = requestAnimationFrame(loop);
  };
  const start = () => {
    if (frame || !visible || document.hidden) return;
    last = 0;
    frame = requestAnimationFrame(loop);
  };
  const stop = () => {
    cancelAnimationFrame(frame);
    frame = 0;
  };
  const onVisibility = () => (document.hidden ? stop() : start());

  resize();
  const resizeObserver = new ResizeObserver(resize);
  resizeObserver.observe(canvas);
  const io = new IntersectionObserver(([entry]) => {
    visible = entry.isIntersecting;
    visible ? start() : stop();
  });
  io.observe(canvas);

  const passive = { passive: true };
  window.addEventListener("touchstart", onTouchStart, passive);
  window.addEventListener("touchmove", onTouchMove, passive);
  window.addEventListener("touchend", onTouchEnd, passive);
  window.addEventListener("touchcancel", onTouchEnd, passive);
  window.addEventListener("pointermove", onPointerMove, passive);
  window.addEventListener("pointerdown", onPointerDown, passive);
  window.addEventListener("pointerup", onPointerUp, passive);
  document.documentElement.addEventListener("mouseleave", onMouseLeave);
  document.addEventListener("visibilitychange", onVisibility);
  start();

  return {
    update: (next) => {
      const resized =
        next.cellSize !== undefined && next.cellSize !== o.cellSize;
      o = { ...o, ...next };
      if (resized) resize();
    },
    destroy: () => {
      stop();
      resizeObserver.disconnect();
      io.disconnect();
      window.removeEventListener("touchstart", onTouchStart);
      window.removeEventListener("touchmove", onTouchMove);
      window.removeEventListener("touchend", onTouchEnd);
      window.removeEventListener("touchcancel", onTouchEnd);
      window.removeEventListener("pointermove", onPointerMove);
      window.removeEventListener("pointerdown", onPointerDown);
      window.removeEventListener("pointerup", onPointerUp);
      document.documentElement.removeEventListener("mouseleave", onMouseLeave);
      document.removeEventListener("visibilitychange", onVisibility);
    },
  };
}

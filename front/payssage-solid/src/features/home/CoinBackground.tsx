import { createEffect, onSettled } from "solid-js";
import { createCoin } from "./coin";

export function CoinBackground(props: { light: boolean; paused: boolean }) {
  let canvas!: HTMLCanvasElement;
  let draw: Awaited<ReturnType<typeof createCoin>> | undefined;
  let time = 0,
    last = 0,
    frame = 0,
    x = 0,
    y = 0,
    dx = 0,
    dy = 0,
    paused = true,
    light = false;
  function paint() {
    const ctx = canvas.getContext("2d");
    if (!ctx || !draw) return;
    const w = canvas.clientWidth,
      h = canvas.clientHeight;
    const narrow = w <= 760;
    const size = narrow ? w * 1.23 : Math.min(w * 0.79, h * 1.47, 1180);
    const cx = narrow ? w * 0.79 : w * 0.5 + Math.min(w * 0.25, 380);
    const cy = narrow ? Math.min(182, h * 0.32) : Math.min(251, h * 0.34);
    ctx.clearRect(0, 0, w, h);
    ctx.save();
    ctx.translate(cx - size / 2, cy - size / 2);
    draw(ctx, size, time, x, y, light);
    ctx.restore();
  }
  function tick(now: number) {
    if (now - last >= 1000 / 30) {
      const dt = Math.min(0.07, (now - last) / 1000);
      last = now;
      time += dt;
      x += (dx - x) * (1 - Math.exp(-dt * 4));
      y += (dy - y) * (1 - Math.exp(-dt * 4));
      paint();
    }
    frame = requestAnimationFrame(tick);
  }
  function sync() {
    cancelAnimationFrame(frame);
    last = performance.now();
    if (draw && !paused && !document.hidden)
      frame = requestAnimationFrame(tick);
  }
  createEffect(
    () => [props.light, props.paused] as const,
    ([bright, stopped]) => {
      light = bright;
      paused = stopped;
      paint();
      sync();
    },
  );
  onSettled(() => {
    let disposed = false;
    function resize() {
      const ratio = Math.min(2, window.devicePixelRatio);
      canvas.width = Math.round(canvas.clientWidth * ratio);
      canvas.height = Math.round(canvas.clientHeight * ratio);
      canvas.getContext("2d")?.setTransform(ratio, 0, 0, ratio, 0, 0);
      paint();
    }
    function pointer(e: PointerEvent) {
      dx = e.clientX / innerWidth - 0.5;
      dy = e.clientY / innerHeight - 0.5;
    }
    function reset() {
      dx = dy = 0;
    }
    const observer = new ResizeObserver(resize);
    observer.observe(canvas);
    window.addEventListener("pointermove", pointer);
    document.addEventListener("pointerleave", reset);
    document.addEventListener("visibilitychange", sync);
    createCoin().then((render) => {
      if (disposed) return;
      draw = render;
      resize();
      sync();
    });
    return () => {
      disposed = true;
      observer.disconnect();
      cancelAnimationFrame(frame);
      window.removeEventListener("pointermove", pointer);
      document.removeEventListener("pointerleave", reset);
      document.removeEventListener("visibilitychange", sync);
    };
  });
  return (
    <canvas
      ref={(el) => {
        canvas = el;
      }}
      aria-hidden="true"
      class="pointer-events-none fixed inset-0 -z-10 h-dvh w-full bg-radial-[at_73%_32%] from-accent/6 to-transparent to-60% mask-l-from-25% mask-l-to-70% md:mask-l-from-40% md:mask-l-to-62%"
    />
  );
}

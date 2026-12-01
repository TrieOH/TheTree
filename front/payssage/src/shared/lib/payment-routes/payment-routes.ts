// Payments leave one source and travel along curves to a payment method.
// Each one that arrives adds its amount to a running balance, which counts up
// smoothly. No framework code, so React and Solid wrap the same engine.

export interface PaymentRoutesOptions {
  methods?: string[];
  // Share of payments each method gets, in the same order as methods.
  weights?: number[];
  color?: string;
  accentColor?: string;
  backgroundColor?: string;
  font?: string;
  // Called every frame with the shown balance and the number of payments.
  // settling is true while the shown balance is still catching up.
  onTick?: (balance: number, count: number, settling: boolean) => void;
}

export interface PaymentRoutesHandle {
  update: (options: PaymentRoutesOptions) => void;
  destroy: () => void;
}

type Payment = { route: number; p: number; speed: number; amount: number };

const defaults: Required<Omit<PaymentRoutesOptions, "onTick">> = {
  methods: ["Pix", "Card", "Boleto", "Wallet"],
  weights: [0.45, 0.3, 0.15, 0.1],
  color: "#141414",
  accentColor: "#e8830c",
  backgroundColor: "#f4f4f4",
  font: "12px sans-serif",
};

const SPAWN_PER_SECOND = 4.2;
const TRAIL = 6;
const SOURCE_X = 10;
const LABEL_SPACE = 62;

export function createPaymentRoutes(
  canvas: HTMLCanvasElement,
  options: PaymentRoutesOptions = {},
): PaymentRoutesHandle {
  const ctx = canvas.getContext("2d");
  if (!ctx) return { update: () => {}, destroy: () => {} };

  let o = { ...defaults, ...options };
  let w = 0;
  let h = 0;
  let payments: Payment[] = [];
  let flash: number[] = o.methods.map(() => 0);
  let target = 0;
  let shown = 0;
  let count = 0;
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
  };

  // Cubic bezier from the source to a method's node.
  const point = (route: number, p: number): [number, number] => {
    const n = o.methods.length;
    const sx = SOURCE_X;
    const sy = h / 2;
    const ex = w - LABEL_SPACE;
    const ey = (h * (route + 1)) / (n + 1);
    const c1x = w * 0.42;
    const c2x = w * 0.55;
    const q = 1 - p;
    const a = q * q * q;
    const b = 3 * q * q * p;
    const c = 3 * q * p * p;
    const d = p * p * p;
    return [
      a * sx + b * c1x + c * c2x + d * ex,
      a * sy + b * sy + c * ey + d * ey,
    ];
  };

  const pickRoute = () => {
    let r = Math.random() * o.weights.reduce((s, x) => s + x, 0);
    for (let i = 0; i < o.weights.length; i++) {
      r -= o.weights[i];
      if (r <= 0) return i;
    }
    return 0;
  };

  const draw = (now: number) => {
    const dt = last ? Math.min((now - last) / 1000, 0.1) : 1 / 60;
    last = now;
    const f = dt * 60;
    ctx.clearRect(0, 0, w, h);

    ctx.strokeStyle = o.color;
    ctx.lineWidth = 1;
    ctx.globalAlpha = 0.14;
    for (let k = 0; k < o.methods.length; k++) {
      ctx.beginPath();
      for (let p = 0; p <= 1.001; p += 0.02) {
        const [x, y] = point(k, p);
        p === 0 ? ctx.moveTo(x, y) : ctx.lineTo(x, y);
      }
      ctx.stroke();
    }

    if (Math.random() < 1 - Math.exp(-SPAWN_PER_SECOND * dt)) {
      payments.push({
        route: pickRoute(),
        p: 0,
        speed: 0.006 + Math.random() * 0.005,
        amount: Math.round((5 + Math.random() * 240) * 100) / 100,
      });
    }

    ctx.fillStyle = o.accentColor;
    payments = payments.filter((pay) => {
      pay.p += pay.speed * f;
      if (pay.p >= 1) {
        flash[pay.route] = 1;
        target += pay.amount;
        count++;
        return false;
      }
      for (let j = 0; j < TRAIL; j++) {
        const [x, y] = point(pay.route, Math.max(0, pay.p - j * 0.012));
        ctx.globalAlpha = j === 0 ? 1 : 0.5 - j * 0.08;
        ctx.beginPath();
        ctx.arc(x, y, j === 0 ? 2.6 : 1.7, 0, Math.PI * 2);
        ctx.fill();
      }
      return true;
    });

    ctx.globalAlpha = 1;
    ctx.fillStyle = o.color;
    ctx.beginPath();
    ctx.arc(SOURCE_X, h / 2, 5, 0, Math.PI * 2);
    ctx.fill();

    ctx.font = o.font;
    ctx.textBaseline = "middle";
    for (let k = 0; k < o.methods.length; k++) {
      const [x, y] = point(k, 1);
      flash[k] *= 0.92 ** f;
      const hot = flash[k] > 0.1;
      ctx.globalAlpha = 1;
      ctx.fillStyle = o.backgroundColor;
      ctx.beginPath();
      ctx.arc(x, y, 5, 0, Math.PI * 2);
      ctx.fill();
      ctx.strokeStyle = hot ? o.accentColor : o.color;
      ctx.globalAlpha = hot ? 1 : 0.5;
      ctx.lineWidth = 1 + flash[k] * 1.5;
      ctx.stroke();
      ctx.fillStyle = o.color;
      ctx.globalAlpha = 0.6 + flash[k] * 0.4;
      ctx.fillText(o.methods[k], x + 11, y);
    }
    ctx.globalAlpha = 1;

    shown += (target - shown) * (1 - 0.88 ** f);
    if (target - shown < 0.005) shown = target;
    o.onTick?.(Math.round(shown * 100) / 100, count, target - shown > 0.5);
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
  document.addEventListener("visibilitychange", onVisibility);
  start();

  return {
    update: (next) => {
      o = { ...o, ...next };
      if (flash.length !== o.methods.length) {
        flash = o.methods.map(() => 0);
        payments = [];
      }
    },
    destroy: () => {
      stop();
      resizeObserver.disconnect();
      io.disconnect();
      document.removeEventListener("visibilitychange", onVisibility);
    },
  };
}

import { useNavigate } from "@tanstack/solid-router";
import { cn } from "@trieoh/ui-solid";
import type { JSX } from "@solidjs/web";
import { For, Show, createSignal } from "solid-js";
import ClipboardIcon from "~icons/lucide/clipboard-list";
import CardIcon from "~icons/lucide/credit-card";
import FingerprintIcon from "~icons/lucide/fingerprint-pattern";
import KeyIcon from "~icons/lucide/key-round";
import TicketIcon from "~icons/lucide/ticket";
import { formatCount } from "@/features/metrics/format";
import type { ServiceMetrics } from "@/features/metrics/model";
import { elbowPath, type Point } from "@/shared/charts/geometry";
import { createWidth } from "@/shared/charts/width";
import { NEEDS, SECRETS, connectedTo, type Need } from "../map";
import { SERVICES, findService, type ServiceId } from "../services";

export const SERVICE_ICON: Record<ServiceId, (props: { class?: string; width?: number; height?: number }) => JSX.Element> = {
  identityx: FingerprintIcon,
  payssage: CardIcon,
  univents: TicketIcon,
  informd: ClipboardIcon,
  wspr: KeyIcon,
};

interface Layout {
  width: number;
  height: number;
  radius: number;
  at: Record<ServiceId, Point>;
  /** Where each name goes, from the circle's center. */
  name: Record<ServiceId, { x: number; y: number; anchor: "start" | "middle" }>;
  line: (need: Need) => { d: string; label?: { x: number; y: number; anchor?: "start" } };
  frame: { d: string; label: Point };
}

/** `x, y, width, height` as a rounded rectangle that starts under WSPR's circle. */
const frame = (x: number, y: number, w: number, h: number, from: number, r = 26) =>
  `M${from} ${y + h}H${x + r}A${r} ${r} 0 0 1 ${x} ${y + h - r}V${y + r}A${r} ${r} 0 0 1 ${x + r} ${y}H${x + w - r}A${r} ${r} 0 0 1 ${x + w} ${y + r}V${y + h - r}A${r} ${r} 0 0 1 ${x + w - r} ${y + h}Z`;

const WIDE: Layout = {
  width: 760,
  height: 460,
  radius: 33,
  at: { univents: [130, 126], payssage: [380, 126], informd: [630, 126], identityx: [380, 270], wspr: [380, 378] },
  name: {
    univents: { x: 0, y: -52, anchor: "middle" },
    payssage: { x: 0, y: -52, anchor: "middle" },
    informd: { x: 0, y: -52, anchor: "middle" },
    identityx: { x: 51, y: 6, anchor: "start" },
    wspr: { x: 0, y: 63, anchor: "middle" },
  },
  line: ({ from, to }) => {
    if (to === "payssage") return { d: "M163 126H347", label: { x: 255, y: 116 } };
    if (from === "payssage") return { d: "M380 159V237" };
    const x = from === "univents" ? 130 : 630;
    return { d: elbowPath([[x, 159], [x, 197], [380, 197], [380, 237]], 18), label: { x: x === 130 ? 255 : 505, y: 187 } };
  },
  frame: { d: frame(12, 12, 736, 366, 380), label: [564, 368] },
};

const TALL: Layout = {
  width: 350,
  height: 512,
  radius: 30,
  at: { univents: [84, 92], payssage: [266, 92], identityx: [175, 232], informd: [175, 356], wspr: [175, 452] },
  name: {
    univents: { x: 0, y: -45, anchor: "middle" },
    payssage: { x: 0, y: -45, anchor: "middle" },
    identityx: { x: 44, y: 6, anchor: "start" },
    informd: { x: 44, y: 6, anchor: "start" },
    wspr: { x: 0, y: 56, anchor: "middle" },
  },
  line: ({ from, to }) => {
    if (to === "payssage") return { d: "M114 92H236", label: { x: 175, y: 82 } };
    if (from === "informd") return { d: "M175 326V262", label: { x: 187, y: 299, anchor: "start" } };
    const x = from === "univents" ? 84 : 266;
    return { d: elbowPath([[x, 122], [x, 162], [175, 162], [175, 202]], 16), label: { x: x === 84 ? 126 : 224, y: 153 } };
  },
  frame: { d: frame(4, 12, 342, 440, 175, 24), label: [272, 442] },
};

type Pointed = { service: ServiceId } | { need: Need } | "secrets" | null;

/**
 * How the products connect. Pointing at a product or a line explains it in the
 * same quiet corner; on a phone a tap explains first, and a button opens.
 */
export function ServiceMap(props: { metrics: readonly ServiceMetrics[] }) {
  const navigate = useNavigate();
  const { ref, width } = createWidth(760);
  const [pointed, setPointed] = createSignal<Pointed>(null, { name: "map-pointed" });
  const tall = () => width() < 620;
  const layout = () => (tall() ? TALL : WIDE);
  const ids = SERVICES.map((s) => s.id);
  const numbers = (id: ServiceId) => props.metrics.find((m) => m.id === id);

  const lit = (id: ServiceId) => {
    const p = pointed();
    if (!p || p === "secrets") return true;
    if ("need" in p) return p.need.from === id || p.need.to === id;
    return connectedTo(p.service, ids).has(id);
  };
  const lineLit = (need: Need | "secrets") => {
    const p = pointed();
    if (!p) return true;
    if (p === "secrets") return need === "secrets";
    if ("need" in p) return p.need === need;
    return need === "secrets" || need.from === p.service || need.to === p.service;
  };
  const open = (id: ServiceId) => void navigate({ to: "/services/$service", params: { service: id } });

  const line = (need: Need | "secrets") => {
    const color = () => findService(need === "secrets" ? SECRETS.to : need.to)!.color;
    const shape = () => (need === "secrets" ? { d: layout().frame.d } : layout().line(need));
    const point = () => setPointed(need === "secrets" ? "secrets" : { need });
    const title = need === "secrets" ? SECRETS.title : `${findService(need.from)!.name} to ${findService(need.to)!.name}`;
    const label = () =>
      need === "secrets"
        ? { x: layout().frame.label[0], y: layout().frame.label[1], anchor: undefined, text: SECRETS.what }
        : { ...layout().line(need).label, text: need.what };
    const active = () => pointed() !== null && lineLit(need);
    return (
      <g
        tabindex="0"
        role="img"
        aria-label={`${title}: ${need === "secrets" ? SECRETS.says : need.says}`}
        class={cn("cursor-help outline-none transition-opacity", !lineLit(need) && "opacity-25")}
        onPointerEnter={point}
        onClick={point}
        onFocus={point}
      >
        <path d={shape().d} fill="none" stroke="transparent" stroke-width="22" pointer-events="stroke" />
        <path d={shape().d} fill="none" stroke={color()} stroke-width={active() ? 2.4 : 1.6} stroke-opacity={active() ? 1 : 0.75} pointer-events="none" />
        <Show when={active()}>
          <path
            d={shape().d}
            fill="none"
            stroke="var(--foreground)"
            stroke-width="2.6"
            stroke-linecap="round"
            stroke-dasharray="0.1 26"
            pointer-events="none"
            class="motion-safe:animate-[map-flow_1.3s_linear_infinite]"
          />
        </Show>
        <Show when={label().x !== undefined}>
          <text x={label().x} y={label().y} text-anchor={label().anchor ?? "middle"} fill={color()} font-size="13" font-weight="500" pointer-events="none">
            {label().text}
          </text>
        </Show>
      </g>
    );
  };

  return (
    <div ref={ref} class="mx-auto w-full max-w-225">
      <div class="relative" onPointerLeave={(event) => event.pointerType === "mouse" && setPointed(null)}>
        <svg viewBox={`0 0 ${layout().width} ${layout().height}`} role="group" aria-label="How the products connect" class="block h-auto w-full">
          {line("secrets")}
          <For each={NEEDS}>{(need) => line(need)}</For>
          <For each={SERVICES}>
            {(service) => {
              const Icon = SERVICE_ICON[service.id];
              const at = () => layout().at[service.id];
              const name = () => layout().name[service.id];
              const r = () => layout().radius;
              const point = () => setPointed({ service: service.id });
              const errors = () => numbers(service.id)?.errors24h ?? 0;
              return (
                // The <g> makes Solid build the link as SVG; on its own, <a> is an HTML one.
                <g>
                  <a
                    href={`/services/${service.id}`}
                    aria-label={service.name}
                    class="group cursor-pointer outline-none"
                    onPointerEnter={point}
                    onFocus={point}
                    onClick={(event) => {
                      if (event.metaKey || event.ctrlKey || event.shiftKey) return;
                      event.preventDefault();
                      if (tall()) point();
                      else open(service.id);
                    }}
                  >
                    <circle cx={at()[0]} cy={at()[1]} r={r() + 7} fill="var(--background)" class="group-focus-visible:stroke-ring group-focus-visible:stroke-2" />
                    <g class={cn("transition-opacity", !lit(service.id) && "opacity-25")}>
                      <circle cx={at()[0]} cy={at()[1]} r={r()} fill={service.color} fill-opacity="0.13" stroke={service.color} stroke-opacity="0.55" stroke-width="1.5" />
                      <g transform={`translate(${at()[0] - 13.5} ${at()[1] - 13.5})`} style={{ color: service.color }}>
                        <Icon width={27} height={27} />
                      </g>
                      <Show when={errors() > 0}>
                        <circle cx={at()[0] + r() * 0.72} cy={at()[1] - r() * 0.72} r="5.5" fill="var(--warn)" stroke="var(--background)" stroke-width="2.5">
                          <title>Server errors today</title>
                        </circle>
                      </Show>
                      <text
                        x={at()[0] + name().x}
                        y={at()[1] + name().y}
                        text-anchor={name().anchor}
                        fill="var(--foreground)"
                        font-size="18"
                        font-weight="600"
                        class="font-heading tracking-[-0.02em]"
                      >
                        {service.name}
                      </text>
                    </g>
                  </a>
                </g>
              );
            }}
          </For>
        </svg>

        {/* The empty corner of the wide map; under it on a phone. */}
        <div
          role="status"
          class={cn(
            "text-[14px] leading-normal text-muted-foreground",
            tall() ? "mt-4 min-h-36 rounded-xl border border-border bg-card p-4" : "pointer-events-none absolute left-[5%] top-[50%] w-[36%]",
          )}
        >
          <Explain pointed={pointed()} tall={tall()} numbers={numbers} onOpen={open} />
        </div>
      </div>
    </div>
  );
}

function Explain(props: {
  pointed: Pointed;
  tall: boolean;
  numbers: (id: ServiceId) => ServiceMetrics | undefined;
  onOpen: (id: ServiceId) => void;
}) {
  const service = () => (props.pointed && props.pointed !== "secrets" && "service" in props.pointed ? findService(props.pointed.service)! : null);
  const text = () => {
    const p = props.pointed;
    if (p === "secrets") return { title: SECRETS.title, says: SECRETS.says };
    if (p && "need" in p) return { title: `${findService(p.need.from)!.name} to ${findService(p.need.to)!.name}`, says: p.need.says };
    return null;
  };
  return (
    <>
      <Show when={service()}>
        {(s) => (
          <>
            <p class="font-heading text-[17px] font-semibold tracking-[-0.02em]" style={{ color: s().color }}>
              {s().name}
            </p>
            <p>
              {s().description} {s().role}
            </p>
            <Show when={props.numbers(s().id)}>
              {(m) => (
                <p class="mt-1 tabular-nums text-foreground">
                  {formatCount(m().requests24h ?? 0)} requests today,{" "}
                  <Show when={(m().errors24h ?? 0) > 0} fallback="no errors">
                    <span class="text-warn">{m().errors24h} errors</span>
                  </Show>
                </p>
              )}
            </Show>
            <Show when={props.tall}>
              <button
                type="button"
                class="mt-3 rounded-lg bg-foreground px-4 py-2.5 text-[14px] font-semibold text-background"
                onClick={() => props.onOpen(s().id)}
              >
                Open {s().name}
              </button>
            </Show>
          </>
        )}
      </Show>
      <Show when={text()}>
        {(t) => (
          <>
            <p class="font-heading text-[17px] font-semibold tracking-[-0.02em] text-foreground">{t().title}</p>
            <p>{t().says}</p>
          </>
        )}
      </Show>
      <Show when={!props.pointed && props.tall}>Tap a product or a line to see what it does.</Show>
    </>
  );
}

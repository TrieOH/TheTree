import { cn } from "@trieoh/ui-solid";
import { For, Show } from "solid-js";
import { SERVICES, findService, type ServiceId } from "@/features/catalog/services";
import type { ServiceMetrics } from "@/features/metrics/model";
import { arcPath } from "@/shared/charts/arc";
import { createReader } from "@/shared/charts/reader";

const SIZE = 456;
const CENTER = SIZE / 2;
const OUTER = 198;
const GAP = 28;
/** A little air between two hours. */
const SLIT = 0.002;
/** An hour with this many requests draws at full weight. */
const FULL = 2_000;

const weight = (requests: number) => Math.min(1, Math.log10(requests + 1) / Math.log10(FULL));
const point = (share: number, radius: number) => ({
  x: CENTER + Math.sin(share * 2 * Math.PI) * radius,
  y: CENTER - Math.cos(share * 2 * Math.PI) * radius,
});

/**
 * The last 24 hours as a clock face: a ring per product, thicker where more
 * people called it. Pressing a product keeps only its things on the page.
 */
export function Dial(props: { services: readonly ServiceMetrics[]; only: ServiceId | null; onOnly: (id: ServiceId | null) => void }) {
  const reader = createReader("dial-hour");
  /** `<requests>|<what they are>`, from the part being read. */
  const pointed = () => {
    const [count, says] = reader.part()?.split("|") ?? [];
    return says ? { count: Number(count), says } : null;
  };
  const now = new Date();
  const hour = now.getHours();
  const hand = (hour + now.getMinutes() / 60) / 24;
  /** `hourly` ends with the current hour. */
  const hourOf = (index: number, length: number) => (((hour - (length - 1 - index)) % 24) + 24) % 24;
  const hourlyOf = (id: ServiceId) => props.services.find((s) => s.id === id)?.hourly ?? [];
  const total = () => {
    const only = props.only;
    return props.services.reduce((sum, s) => sum + (only === null || s.id === only ? (s.requests24h ?? 0) : 0), 0);
  };
  const toggle = (id: ServiceId) => props.onOnly(props.only === id ? null : id);

  return (
    <div>
      <div class="relative mx-auto max-w-[380px]">
        <svg
          viewBox={`0 0 ${SIZE} ${SIZE}`}
          class="block w-full"
          role="img"
          aria-label={`Requests per hour for each product over the last 24 hours, ${total().toLocaleString("en")} in all`}
          ref={reader.ref}
        >
          <For each={SERVICES}>
            {(service, ring) => {
              const radius = () => OUTER - ring() * GAP;
              return (
                <g class={cn("transition-opacity", props.only !== null && props.only !== service.id && "opacity-15")}>
                  <circle cx={CENTER} cy={CENTER} r={radius()} fill="none" stroke="var(--grid)" />
                  <For each={hourlyOf(service.id)}>
                    {(count, i) => {
                      const from = () => hourOf(i(), hourlyOf(service.id).length);
                      const says = () => `${count}|${service.name}, ${from()}h to ${(from() + 1) % 24}h`;
                      return (
                        <Show when={count > 0}>
                          <path
                            d={arcPath(CENTER, radius(), from() / 24 + SLIT, (from() + 1) / 24 - SLIT)}
                            fill="none"
                            stroke={service.color}
                            stroke-width={3 + weight(count) * 20}
                            opacity={0.35 + weight(count) * 0.65}
                            data-part={says()}
                            data-tap-first
                            class={cn("cursor-pointer hover:stroke-foreground", reader.part() === says() && "stroke-foreground")}
                            onClick={() => toggle(service.id)}
                          />
                        </Show>
                      );
                    }}
                  </For>
                </g>
              );
            }}
          </For>
          <For each={[0, 3, 6, 9, 12, 15, 18, 21]}>
            {(at) => (
              <text
                x={point(at / 24, 219).x}
                y={point(at / 24, 219).y + 4.5}
                text-anchor="middle"
                font-size="12.5"
                fill="var(--muted-foreground)"
              >
                {`${at}h`}
              </text>
            )}
          </For>
          <line
            x1={point(hand, 66).x}
            y1={point(hand, 66).y}
            x2={point(hand, 210).x}
            y2={point(hand, 210).y}
            stroke="var(--foreground)"
            stroke-width="1.5"
          />
        </svg>
        <p class="pointer-events-none absolute inset-0 grid place-content-center text-center" aria-live="polite">
          <b class="block font-heading text-[26px] font-semibold leading-none tracking-[-0.05em] tabular-nums">
            {(pointed()?.count ?? total()).toLocaleString("en")}
          </b>
          <span class="mx-auto mt-1 block max-w-[92px] text-[12px] leading-snug text-muted-foreground">
            {pointed()?.says ?? `${props.only ? `${findService(props.only)!.name} ` : ""}requests in 24 hours`}
          </span>
        </p>
      </div>
      <div class="mt-1 flex flex-wrap justify-center gap-0.5" role="group" aria-label="Show one product">
        <For each={SERVICES}>
          {(service) => (
            <button
              type="button"
              aria-pressed={props.only === service.id ? "true" : "false"}
              onClick={() => toggle(service.id)}
              class={cn(
                "flex items-center gap-1.5 rounded-md px-2 py-1.5 text-[14px] font-medium hover:bg-foreground/[0.07] focus-visible:outline-2 focus-visible:outline-ring",
                props.only === service.id && "bg-foreground/[0.07]",
              )}
            >
              <i class="size-2 rounded-full" style={{ "background-color": service.color }} />
              {service.name}
            </button>
          )}
        </For>
      </div>
    </div>
  );
}

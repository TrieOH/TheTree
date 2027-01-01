import { createUniqueId, For } from "solid-js";
import type { Block } from "../model/dashboard";

// Decorative thumbnails only. The full preview uses the wallet's actual data.
export function BlockSketch(props: { id: Block }) {
  const fade = createUniqueId();
  const line =
    "M0 56 C18 56 20 30 37 32 S57 51 78 29 S102 37 124 17 S145 14 160 5";
  const sketches = {
    volume: () => (
      <svg
        viewBox="0 0 160 64"
        preserveAspectRatio="none"
        class="size-full text-accent"
      >
        <defs>
          <linearGradient id={fade} x2="0" y2="1">
            <stop stop-color="currentColor" stop-opacity=".24" />
            <stop offset="1" stop-color="currentColor" stop-opacity="0" />
          </linearGradient>
        </defs>
        <path d={line + " V64 H0 Z"} fill={`url(#${fade})`} />
        <path
          d={line}
          stroke="currentColor"
          stroke-width="2"
          vector-effect="non-scaling-stroke"
          fill="none"
        />
      </svg>
    ),
    summary: () => (
      <div class="flex h-full items-center gap-[6%]">
        <For each={[1, 2, 3, 4]}>
          {(n) => (
            <div class="flex-1 space-y-2">
              <div class="h-1.5 w-2/5 rounded-full bg-foreground/10" />
              <div
                class={
                  n === 1
                    ? "h-4 rounded-md bg-accent/65"
                    : "h-4 w-4/5 rounded-md bg-foreground/15"
                }
              />
            </div>
          )}
        </For>
      </div>
    ),
    methods: () => (
      <div class="flex h-full items-center justify-center gap-6">
        <svg
          viewBox="0 0 64 64"
          class="size-16 -rotate-90 fill-none stroke-8"
        >
          <circle cx="32" cy="32" r="26" class="stroke-foreground/10" />
          <circle
            cx="32"
            cy="32"
            r="26"
            stroke-dasharray="98 170"
            stroke-linecap="round"
            class="stroke-accent/80"
          />
        </svg>
        <div class="w-1/3 space-y-3">
          <div class="h-2 rounded-full bg-accent/35" />
          <div class="h-2 w-2/3 rounded-full bg-foreground/10" />
        </div>
      </div>
    ),
    status: () => (
      <div class="flex h-full items-end gap-1.5">
        <For each={[22, 42, 36, 60, 52, 38, 65, 85, 55, 72, 95, 80]}>
          {(height) => (
            <div
              class={
                height > 75
                  ? "flex-1 rounded-t bg-accent/75"
                  : "flex-1 rounded-t bg-accent/20"
              }
              style={{ height: height + "%" }}
            />
          )}
        </For>
      </div>
    ),
    hours: () => (
      <div class="grid h-full grid-cols-12 gap-1">
        <For each={Array.from({ length: 60 }, (_, i) => i)}>
          {(i) => (
            <span
              class="rounded-sm bg-accent"
              style={{
                opacity:
                  0.12 +
                  0.75 * Math.pow(Math.sin((i % 12) * 0.28 + i * 0.02), 4),
              }}
            />
          )}
        </For>
      </div>
    ),
    outcome: () => (
      <svg
        viewBox="0 0 160 64"
        preserveAspectRatio="none"
        class="size-full fill-none stroke-2"
      >
        <path
          d={line}
          class="stroke-accent"
          vector-effect="non-scaling-stroke"
        />
        <path
          d="M0 38 Q20 25 40 44 T80 46 T120 50 T160 39"
          class="stroke-muted-foreground/45"
          vector-effect="non-scaling-stroke"
        />
      </svg>
    ),
    refusals: () => (
      <div class="flex h-full flex-col justify-around">
        <For each={[82, 56, 35, 18]}>
          {(width) => (
            <div class="h-2 rounded-full bg-accent/10">
              <div
                class="h-full rounded-full bg-accent/60"
                style={{ width: width + "%" }}
              />
            </div>
          )}
        </For>
      </div>
    ),
    attention: () => <Rows alerts />,
    recent: () => <Rows />,
  };
  return (
    <div aria-hidden="true" class="mx-5 mt-2 mb-5 h-16">
      {sketches[props.id]()}
    </div>
  );
}
function Rows(props: { alerts?: boolean }) {
  return (
    <div class="flex h-full flex-col justify-around">
      <For each={[52, 36, 44]}>
        {(width) => (
          <div class="flex items-center gap-3">
            <div
              class={
                props.alerts
                  ? "size-2 rounded-full bg-accent/70"
                  : "size-3 rounded bg-foreground/10"
              }
            />
            <div
              class="h-1.5 rounded-full bg-foreground/15"
              style={{ width: width + "%" }}
            />
            <div class="ml-auto h-1.5 w-[15%] rounded-full bg-foreground/10" />
            <div
              class={
                props.alerts ? "hidden" : "h-2 w-[8%] rounded-full bg-accent/35"
              }
            />
          </div>
        )}
      </For>
    </div>
  );
}

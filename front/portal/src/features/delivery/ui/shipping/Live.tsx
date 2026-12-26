import { cn } from "@trieoh/ui-solid";
import { For, Show } from "solid-js";
import { SERVICE_ICON } from "@/features/catalog/ui/ServiceMap";
import { Mark } from "@/shared/ui/mark";
import type { Deploy } from "../../model";
import { versionOf } from "../../releases";
import { LANES, liveNow, type Lane } from "../../shipping";
import { timeAgo } from "../../stats";

/** What each product runs right now. Pressing one shows only its releases. */
export function Live(props: {
  production: readonly Deploy[];
  deploys: readonly Deploy[];
  only: Lane["id"] | null;
  onOnly: (id: Lane["id"] | null) => void;
}) {
  return (
    <div class="grid grid-cols-3 gap-1 px-2 pt-5 sm:px-5 md:grid-cols-6" role="group" aria-label="What is live now">
      <For each={LANES}>
        {(lane) => {
          const Icon = lane.id === "portal" ? undefined : SERVICE_ICON[lane.id];
          return (
            <button
              type="button"
              aria-pressed={props.only === lane.id ? "true" : "false"}
              onClick={() => props.onOnly(props.only === lane.id ? null : lane.id)}
              class={cn(
                "flex flex-col items-center rounded-xl px-1.5 py-3 transition-[opacity,background-color] hover:bg-card focus-visible:outline-2 focus-visible:outline-ring",
                props.only === lane.id && "bg-card",
                props.only !== null && props.only !== lane.id && "opacity-40",
              )}
            >
              <span
                class="mb-2 grid size-11.5 place-items-center rounded-full border-[1.5px]"
                style={{
                  color: lane.color,
                  "background-color": `color-mix(in srgb, ${lane.color} 13%, transparent)`,
                  "border-color": `color-mix(in srgb, ${lane.color} 55%, transparent)`,
                }}
              >
                {Icon ? <Icon class="size-5.5" /> : <Mark plain class="size-5.5" />}
              </span>
              <b class="font-heading text-[15px] font-semibold tracking-[-0.02em]">{lane.name}</b>
              <Show when={liveNow(props.production, props.deploys, lane)} fallback={<span class="text-[13px] text-muted-foreground">not live yet</span>}>
                {(deploy) => (
                  <>
                    <span class="text-[13.5px] tabular-nums">{versionOf(deploy().tag)}</span>
                    <small class="text-[12.5px] text-muted-foreground">{timeAgo(deploy().at)}</small>
                  </>
                )}
              </Show>
            </button>
          );
        }}
      </For>
    </div>
  );
}

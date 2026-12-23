import type { JSX } from "@solidjs/web";
import { For, Show } from "solid-js";
import BackIcon from "~icons/lucide/chevron-left";
import NextIcon from "~icons/lucide/chevron-right";
import type { levelsOf } from "../trie";
import { NodeText } from "./Tree";

/** The same tree on a phone: one level at a time, as a list. */
export function Levels(props: {
  levels: ReturnType<typeof levelsOf>;
  onPick: (at: number) => void;
  onBack: () => void;
  /** The open thing itself, above what it leads to. */
  children: JSX.Element;
}) {
  const here = () => props.levels[props.levels.length - 1];
  return (
    <div class="px-4 pb-8">
      <Show when={props.levels.length > 1}>
        <button type="button" onClick={() => props.onBack()} class="-ml-1 flex items-center gap-1 py-3 text-[14px] text-muted-foreground">
          <BackIcon class="size-4" aria-hidden="true" />
          {props.levels[props.levels.length - 2].node.label}
        </button>
      </Show>
      <Show when={here().node.entry} fallback={<Show when={props.levels.length > 1}><h2 class="pb-1 font-heading text-[22px] font-semibold tracking-[-0.04em]">{here().node.label}</h2></Show>}>
        {props.children}
        <Show when={here().kids.length > 0}>
          <h3 class="mt-7 font-heading text-[16px] font-semibold">Leads to</h3>
        </Show>
      </Show>
      <ul class="divide-y divide-border">
        <For each={here().kids} keyed={(kid) => kid.id}>
          {(kid, at) => (
            <li>
              <button type="button" onClick={() => props.onPick(at())} class="flex min-h-12 w-full items-center gap-3 py-2.5 text-left">
                <span class={kid().entry ? "min-w-0 flex-1" : "min-w-0 flex-1 font-heading text-[17px] font-semibold tracking-[-0.03em]"}>
                  <NodeText node={kid()} />
                </span>
                <NextIcon class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
              </button>
            </li>
          )}
        </For>
      </ul>
    </div>
  );
}

import { Callout } from "@trieoh/ui-solid";
import { For, Show } from "solid-js";
import { Link } from "@tanstack/solid-router";
import { RELATION_LABELS, relationsOf } from "../adr";
import { decisionByNumber } from "../catalog";
import type { DocMeta } from "../types";

/** Shown above a decision that a later one replaced. */
export function SupersededNotice(props: { meta: DocMeta }) {
  return (
    <Show when={props.meta.superseded_by}>
      {(number) => (
        <Callout tone="warning" class="mb-7" title="This decision was replaced">
          Read <Decision number={number()} class="underline underline-offset-[3px] hover:text-accent" /> for how things work now.
        </Callout>
      )}
    </Show>
  );
}

/** `ADR-0011` and its title, linked when that decision is in the repo. */
function Decision(props: { number: string; class?: string }) {
  return (
    <Show when={decisionByNumber(props.number)} fallback={<span class="font-mono text-[12.5px]">{props.number}</span>}>
      {(found) => (
        <Link to="/docs/$category/$slug" params={{ category: "decisions", slug: found().slug }} class={props.class}>
          <span class="font-mono text-[12.5px] text-muted-foreground">{props.number.replace("ADR-", "")}</span>{" "}
          <span class="ml-1.5">{found().meta.title}</span>
        </Link>
      )}
    </Show>
  );
}

/** Below a decision: what it replaced or changed, what changed it, and the folders it's about. */
export function DecisionLinks(props: { meta: DocMeta }) {
  return (
    <>
      <For each={relationsOf(props.meta)}>
        {([kind, numbers]) => (
          <section class="mt-8">
            <h2 class="mb-1 font-heading text-[20px] font-semibold tracking-[-0.03em]">{RELATION_LABELS[kind]}</h2>
            <ul class="divide-y divide-border border-b border-border">
              <For each={numbers}>
                {(number) => (
                  <li>
                    <Decision number={number} class="block py-2 hover:text-accent" />
                  </li>
                )}
              </For>
            </ul>
          </section>
        )}
      </For>
      <Show when={props.meta.scope?.length}>
        <section class="mt-8">
          <h2 class="mb-1.5 font-heading text-[20px] font-semibold tracking-[-0.03em]">Applies to</h2>
          <ul class="flex flex-wrap gap-x-4 gap-y-1">
            <For each={props.meta.scope}>{(path) => <li class="font-mono text-[12.5px] text-muted-foreground wrap-anywhere">{path}</li>}</For>
          </ul>
        </section>
      </Show>
    </>
  );
}

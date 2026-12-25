import { CopyButton, cn } from "@trieoh/ui-solid";
import { For, Show, createSignal } from "solid-js";
import { SectionTabs } from "@/features/admin/shell/SectionTabs";
import { tokenizeJson } from "@/features/profiles/model/tokenize-json";
import type { ClaimGroup } from "../model/claims";

export interface JsonPart {
  title: string;
  value: unknown;
  /** Matches the color of this part in the pasted token. */
  color?: string;
}

const VIEWS = [
  { id: "claims", label: "Claims" },
  { id: "json", label: "JSON" },
] as const;

/** What the credential says: readable first, or exactly as it is. */
export function Contents(props: { claims: ClaimGroup[]; json: JsonPart[] }) {
  const [view, setView] = createSignal<"claims" | "json">("claims");
  return (
    <div class="overflow-hidden rounded-2xl border border-border bg-card">
      <div class="border-b border-border p-2.5">
        <SectionTabs
          ariaLabel="View"
          items={VIEWS}
          value={view()}
          onChange={setView}
        />
      </div>
      <Show
        when={view() === "claims"}
        fallback={
          <div class="divide-y divide-border">
            <For each={props.json}>{(part) => <JsonBlock {...part} />}</For>
          </div>
        }
      >
        <div class="divide-y divide-border">
          <For each={props.claims}>
            {(group) => (
              <section>
                <h2 class="bg-muted/30 px-4 py-2 text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">
                  {group.title}
                </h2>
                <dl class="divide-y divide-border/60">
                  <For each={group.rows}>
                    {(row) => (
                      <div class="grid min-h-11 grid-cols-[104px_minmax(0,1fr)] items-center gap-3 py-1.5 pr-2 pl-4 text-[13px] sm:grid-cols-[128px_minmax(0,1fr)]">
                        <dt class="wrap-anywhere text-muted-foreground">
                          {row.label}
                        </dt>
                        <dd class="flex min-w-0 items-center justify-between gap-2">
                          <span
                            class={cn(
                              "min-w-0 wrap-anywhere",
                              row.code && "font-mono text-xs",
                            )}
                          >
                            {row.value}
                          </span>
                          <Show when={row.code}>
                            <CopyButton
                              size="sm"
                              text={row.value}
                              label={`Copy ${row.label}`}
                              copiedLabel="Copied"
                            />
                          </Show>
                        </dd>
                      </div>
                    )}
                  </For>
                </dl>
              </section>
            )}
          </For>
        </div>
      </Show>
    </div>
  );
}

function JsonBlock(props: JsonPart) {
  const code = () => JSON.stringify(props.value, null, 2);
  return (
    <section>
      <div class="flex h-10 items-center justify-between bg-muted/30 pr-2 pl-4">
        <h2
          class={cn(
            "text-[11px] font-semibold tracking-wider uppercase",
            props.color ?? "text-muted-foreground",
          )}
        >
          {props.title}
        </h2>
        <CopyButton
          size="sm"
          text={code}
          label={`Copy ${props.title.toLowerCase()}`}
          copiedLabel="Copied"
        />
      </div>
      <pre class="overflow-x-auto p-4 font-mono text-xs leading-6">
        <For each={tokenizeJson(code())}>
          {(token) => <span class={token.cls}>{token.text}</span>}
        </For>
      </pre>
    </section>
  );
}

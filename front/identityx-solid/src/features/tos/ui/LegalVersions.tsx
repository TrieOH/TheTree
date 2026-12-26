import type { QueryObserverResult } from "@tanstack/query-core";
import type { LegalDocumentVersion } from "@trieoh/identityx-api/schemas";
import { Badge, Button, Markdown, cn } from "@trieoh/ui-solid";
import { For, Show, type Accessor } from "solid-js";
import Eye from "~icons/lucide/eye";
import Undo2 from "~icons/lucide/undo-2";
import { formatTimestamp } from "@/features/domains/model";
import type { useLegalActions } from "../hooks/useLegalActions";
import { LegalList } from "./LegalList";

function isWithdrawable(version: LegalDocumentVersion): boolean {
  if (version.change !== "major" || version.withdrawn_at) return false;
  return new Date(version.effective_at).getTime() > Date.now();
}

export function LegalVersions(props: {
  query: Accessor<QueryObserverResult<LegalDocumentVersion[], Error>>;
  liveVersion?: string;
  actions: Pick<ReturnType<typeof useLegalActions>,
    "selectedVersion" | "setSelectedVersion" | "busy" | "handleInspectVersion" | "handleWithdraw">;
}) {
  return (
    <div class="flex flex-col gap-5">
      <div class="overflow-hidden rounded-xl border border-border bg-card">
        <LegalList
          query={props.query}
          what="published versions"
          emptyTitle="No published versions yet"
          emptyDescription="Publish the first one from the Editor tab."
        >
          <ul class="divide-y divide-border">
            <For each={props.query().data ?? []}>
              {(ver) => (
                <li
                  class={cn(
                    "grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1 px-4 py-3.5 sm:px-5",
                    props.actions.selectedVersion()?.version === ver.version &&
                    "bg-accent/5",
                  )}
                >
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="font-mono text-sm font-semibold text-foreground">
                      v{ver.version}
                    </span>
                    <Badge
                      variant={
                        ver.change === "major" ? "outline" : "muted"
                      }
                      class="capitalize"
                    >
                      {ver.change}
                    </Badge>
                    <Show when={ver.version === props.liveVersion}>
                      <Badge variant="success">Live</Badge>
                    </Show>
                    <Show when={ver.withdrawn_at}>
                      <Badge
                        variant="destructive"
                        class="dark:text-destructive"
                      >
                        Withdrawn
                      </Badge>
                    </Show>
                  </div>
                  {/* On a phone the buttons share only the first line, and the text gets the full width. */}
                  <div class="row-start-2 space-y-1 max-sm:col-span-2">
                    <p class="text-[13px] text-foreground">
                      {ver.summary}
                    </p>
                    <p class="flex flex-wrap gap-x-1.5 text-xs text-muted-foreground">
                      <span>
                        Published {formatTimestamp(ver.published_at)}
                      </span>
                      <span aria-hidden="true" class="max-sm:hidden">
                        ·
                      </span>
                      <span>
                        Effective {formatTimestamp(ver.effective_at)}
                      </span>
                    </p>
                  </div>
                  <div class="col-start-2 row-start-1 flex items-center gap-1.5 sm:row-span-2">
                    <Show when={isWithdrawable(ver)}>
                      <Button
                        variant="ghost"
                        size="sm"
                        class="px-2.5 text-xs text-destructive hover:text-destructive"
                        disabled={props.actions.busy() !== null}
                        onClick={() => void props.actions.handleWithdraw(ver.version)}
                      >
                        <Undo2 class="size-3.5" aria-hidden="true" />
                        Withdraw
                      </Button>
                    </Show>
                    <Button
                      variant="outline"
                      size="sm"
                      class="text-xs"
                      disabled={props.actions.busy() !== null}
                      onClick={() =>
                        void props.actions.handleInspectVersion(ver.version)
                      }
                    >
                      <Eye class="size-3.5" aria-hidden="true" />
                      View
                    </Button>
                  </div>
                </li>
              )}
            </For>
          </ul>
        </LegalList>
      </div>

      <Show when={props.actions.selectedVersion()}>
        {(ver) => (
          <section class="overflow-hidden rounded-xl border border-border bg-card">
            <div class="flex items-center justify-between gap-3 border-b border-border bg-background/30 px-4 py-2 sm:px-5">
              <p class="min-w-0 truncate text-xs text-muted-foreground">
                <span class="font-mono font-semibold text-foreground">
                  v{ver().version}
                </span>{" "}
                · {ver().summary}
              </p>
              <Button
                variant="ghost"
                size="sm"
                class="px-2.5 text-xs"
                onClick={() => props.actions.setSelectedVersion(null)}
              >
                Close
              </Button>
            </div>
            <div class="max-h-120 overflow-y-auto p-5 sm:p-6">
              <Markdown
                source={ver().content}
                class="mx-auto max-w-[72ch]"
              />
            </div>
          </section>
        )}
      </Show>
    </div>
  );
}

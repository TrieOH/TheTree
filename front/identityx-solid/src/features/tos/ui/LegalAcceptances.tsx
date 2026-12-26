import { useQuery } from "@trieoh/front-core-solid";
import type { LegalAcceptanceSource } from "@trieoh/identityx-api/schemas";
import { Avatar, Button, CopyButton, cn } from "@trieoh/ui-solid";
import { For } from "solid-js";
import Download from "~icons/lucide/download";
import { formatTimestamp } from "@/features/domains/model";
import { projectLegalAcceptancesQueryOptions, type ProjectLegalKind } from "../api";
import { LegalList } from "./LegalList";

const ACCEPTANCE_SOURCES: Record<LegalAcceptanceSource, string> = {
  sign_up: "Sign-up",
  set_password: "Password setup",
  signed_in: "Signed in",
  project_creation: "Project creation",
  ownership_transfer: "Ownership transfer",
};

const acceptanceColumns =
  "sm:grid-cols-[minmax(0,1.4fr)_5rem_minmax(0,9rem)_10rem] sm:items-center sm:gap-4";

export function LegalAcceptances(props: {
  projectId: string;
  kind: ProjectLegalKind;
  activeUsers: number;
  busy: string | null;
  onExport: () => void;
}) {
  const acceptancesQuery = useQuery(() =>
    projectLegalAcceptancesQueryOptions(props.projectId, props.kind),
  );
  return (
    <div class="overflow-hidden rounded-xl border border-border bg-card">
      <div class="flex flex-wrap items-center justify-between gap-4 border-b border-border px-4 py-4 sm:px-5">
        <dl class="flex flex-wrap items-center gap-x-8 gap-y-3">
          <Stat
            label="Active users"
            value={props.activeUsers}
          />
          <Stat
            label="Acceptances"
            value={acceptancesQuery().data?.length ?? 0}
          />
        </dl>
        <Button
          variant="outline"
          size="sm"
          disabled={props.busy !== null}
          onClick={() => void props.onExport()}
        >
          <Download class="size-3.5" aria-hidden="true" />
          {props.busy === "export" ? "Exporting…" : "Export CSV"}
        </Button>
      </div>

      <LegalList
        query={acceptancesQuery}
        what="acceptances"
        emptyTitle="No acceptances yet"
        emptyDescription="They appear here as people agree to this document."
      >
        <div
          class={cn(
            "hidden border-b border-border bg-background/40 px-5 py-2 text-xs font-medium tracking-wider text-muted-foreground uppercase sm:grid",
            acceptanceColumns,
          )}
        >
          <span>User</span>
          <span>Version</span>
          <span>Source</span>
          <span class="text-right">Accepted</span>
        </div>
        <ul class="divide-y divide-border text-xs">
          <For each={acceptancesQuery().data ?? []}>
            {(acc) => (
              <li
                class={cn(
                  "grid grid-cols-[1fr_auto] items-center gap-x-4 gap-y-1.5 px-4 py-3 sm:px-5",
                  acceptanceColumns,
                )}
              >
                <div class="flex min-w-0 items-center gap-3 max-sm:col-span-2">
                  <Avatar
                    name={acc.actor_email || "Deleted account"}
                    class="size-8 shrink-0 rounded-full border-none bg-accent/15 text-accent"
                  />
                  <div class="min-w-0">
                    <p class="truncate text-sm font-medium text-foreground">
                      {acc.actor_email || "Deleted account"}
                    </p>
                    <div class="flex items-center gap-1 font-mono text-muted-foreground">
                      <span class="truncate" title={acc.actor_id}>
                        {acc.actor_id.slice(0, 8)}…
                        {acc.actor_id.slice(-4)}
                      </span>
                      <CopyButton
                        size="sm"
                        class="size-5"
                        text={acc.actor_id}
                        label="Copy actor ID"
                        copiedLabel="Copied"
                      />
                    </div>
                  </div>
                </div>
                <div class="flex items-center gap-1.5 max-sm:pl-11">
                  <span class="font-mono font-medium text-foreground">
                    v{acc.version}
                  </span>
                  <span class="text-muted-foreground uppercase">
                    {acc.language}
                  </span>
                </div>
                <span class="truncate text-muted-foreground max-sm:hidden">
                  {ACCEPTANCE_SOURCES[acc.source] ?? acc.source}
                </span>
                <time
                  datetime={acc.accepted_at}
                  class="text-right text-muted-foreground tabular-nums"
                >
                  {formatTimestamp(acc.accepted_at)}
                </time>
              </li>
            )}
          </For>
        </ul>
      </LegalList>
    </div>
  );
}

function Stat(props: { label: string; value: number }) {
  return (
    <div>
      <dt class="text-xs text-muted-foreground">{props.label}</dt>
      <dd class="font-heading text-xl font-semibold tracking-tight tabular-nums">
        {props.value.toLocaleString()}
      </dd>
    </div>
  );
}

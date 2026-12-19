import type { APIKey } from "@trieoh/identityx-api/schemas";
import { useQuery } from "@trieoh/front-core-solid";
import { Badge, Button, CopyButton } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import Ban from "~icons/lucide/ban";
import { Panel } from "@/features/admin/shell/Panel";
import { date, Records } from "@/features/admin/shell/Records";
import { CreateAccessDialog } from "@/features/projects/ui/CreateAccessDialog";
import { appQueryClient } from "@/shared/lib/query-client";
import { apiKeyKeys, projectApiKeysQueryOptions } from "../api";
import { RevokeApiKeyDialog } from "./RevokeApiKeyDialog";

function keyStatus(item: APIKey): "Revoked" | "Expired" | "Active" {
  if (item.revoked_at) return "Revoked";
  if (item.expires_at && Date.parse(item.expires_at) <= Date.now())
    return "Expired";
  return "Active";
}

export function ProjectApiKeysPage(props: { projectId: string }) {
  const query = useQuery(() => projectApiKeysQueryOptions(props.projectId));
  const [creating, setCreating] = createSignal(false);
  const [revoking, setRevoking] = createSignal<APIKey>();

  return (
    <>
      <Panel query={query}>
        {(items) => (
          <Records<APIKey>
            title="API keys"
            tableClass="max-[681px]:[&_:is(td,th):is(:nth-child(2),:nth-child(4))]:hidden"
            data={items()}
            createAction={{
              label: "New API key",
              onClick: () => setCreating(true),
            }}
            emptyTitle="No API keys"
            empty="Create an API key for server-to-server authentication."
            filterFields={["name", "display_prefix", keyStatus]}
            sortFields={[
              {
                key: "name",
                label: "Name",
                ascLabel: "A to Z",
                descLabel: "Z to A",
              },
              { key: "display_prefix", label: "Prefix" },
              {
                key: "created_at",
                label: "Created",
                ascLabel: "Oldest first",
                descLabel: "Newest first",
              },
            ]}
            columns={[
              {
                id: "name",
                header: "Name",
                class: "font-medium",
                cell: (item) => (
                  <div class="min-w-0">
                    <span class="truncate">{item.name}</span>
                    <p class="hidden max-[681px]:block truncate font-mono text-xs font-normal text-muted-foreground">
                      {item.display_prefix}
                    </p>
                  </div>
                ),
              },
              {
                id: "prefix",
                header: "Prefix",
                cell: (item) => (
                  <span class="inline-flex items-center gap-1.5">
                    <code class="font-mono text-xs text-muted-foreground">
                      {item.display_prefix}
                    </code>
                    <CopyButton
                      text={item.display_prefix}
                      label="Copy prefix"
                      copiedLabel="Copied"
                    />
                  </span>
                ),
              },
              {
                id: "status",
                header: "Status",
                cell: (item) => {
                  const status = keyStatus(item);
                  return (
                    <Badge
                      variant={
                        status === "Active"
                          ? "success"
                          : status === "Revoked"
                            ? "destructive"
                            : "secondary"
                      }
                    >
                      {status}
                    </Badge>
                  );
                },
              },
              {
                id: "created",
                header: "Created",
                class: "text-muted-foreground whitespace-nowrap",
                cell: (item) => date(item.created_at),
              },
              {
                id: "actions",
                header: "",
                class: "w-px whitespace-nowrap text-right",
                cell: (item) => (
                  <Show when={keyStatus(item) === "Active"}>
                    <Button
                      size="sm"
                      variant="ghost"
                      aria-label={`Revoke ${item.name}`}
                      class="text-destructive hover:text-destructive"
                      onClick={() => setRevoking(item)}
                    >
                      <Ban class="size-4" aria-hidden="true" />
                    </Button>
                  </Show>
                ),
              },
            ]}
          />
        )}
      </Panel>

      <Show keyed when={creating() && props.projectId}>
        {(projectId) => (
          <CreateAccessDialog
            kind="API key"
            projectId={projectId}
            close={() => setCreating(false)}
            refresh={() =>
              void appQueryClient.invalidateQueries({
                queryKey: apiKeyKeys.project(projectId),
              })
            }
          />
        )}
      </Show>

      <Show keyed when={revoking()}>
        {(apiKey) => (
          <RevokeApiKeyDialog
            projectId={props.projectId}
            apiKey={apiKey}
            close={() => setRevoking(undefined)}
          />
        )}
      </Show>
    </>
  );
}

import type { APIKey } from "@trieoh/identityx-api/schemas";
import { useQuery } from "@trieoh/front-core-solid";
import { Badge, Button, Combobox, CopyButton } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import Ban from "~icons/lucide/ban";
import { Panel } from "@/features/admin/shell/Panel";
import { date, Records } from "@/features/admin/shell/Records";
import { CreateAccessDialog } from "@/features/projects/ui/CreateAccessDialog";
import { appQueryClient } from "@/shared/lib/query-client";
import { apiKeyKeys, projectApiKeysQueryOptions } from "../api";
import { RevokeApiKeyDialog } from "./RevokeApiKeyDialog";

const statusFilterOptions = [
  { value: "", label: "All statuses" },
  { value: "Active", label: "Active" },
  { value: "Expired", label: "Expired" },
  { value: "Revoked", label: "Revoked" },
];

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
  const [statusFilter, setStatusFilter] = createSignal("");

  return (
    <>
      <Panel query={query}>
        {(items) => (
          <Records<APIKey>
            title="API keys"
            tableClass="ix-compact-records ix-keys"
            data={
              statusFilter()
                ? items().filter((item) => keyStatus(item) === statusFilter())
                : items()
            }
            createAction={{
              label: "New API key",
              onClick: () => setCreating(true),
            }}
            emptyTitle="No API keys"
            empty="Create an API key for server-to-server authentication."
            filterKey={statusFilter()}
            filterFields={["name", "display_prefix", keyStatus]}
            actions={
              <Show when={items().length > 0 || statusFilter()}>
                <Combobox
                  aria-label="Filter by status"
                  placeholder="All statuses"
                  class="w-36"
                  options={statusFilterOptions}
                  value={statusFilter()}
                  onChange={(value) => setStatusFilter(value ?? "")}
                />
              </Show>
            }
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
                    <span class="block truncate" title={item.name}>
                      {item.name}
                    </span>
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

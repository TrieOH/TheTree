import {
  disableOAuthProvider,
  enableOAuthProvider,
} from "@trieoh/identityx-api";
import type { OAuthProviderOutput } from "@trieoh/identityx-api/schemas";
import { useQuery } from "@trieoh/front-core-solid";
import { Badge, Button, CopyButton, toast } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import Pencil from "~icons/lucide/pencil";
import Power from "~icons/lucide/power";
import Trash2 from "~icons/lucide/trash-2";
import { httpMessage } from "@/features/admin/shell/errors";
import { Panel } from "@/features/admin/shell/Panel";
import { Records } from "@/features/admin/shell/Records";
import { appQueryClient } from "@/shared/lib/query-client";
import { oauthKeys, projectOAuthProvidersQueryOptions } from "../api";
import { SUPPORTED_OAUTH_PROVIDERS } from "../model";
import { DeleteOAuthProviderDialog } from "./DeleteOAuthProviderDialog";
import { OAuthProviderDialog } from "./OAuthProviderDialog";

export function ProjectOAuthPage(props: { projectId: string }) {
  const query = useQuery(() =>
    projectOAuthProvidersQueryOptions(props.projectId),
  );
  const [dialog, setDialog] = createSignal<
    { mode: "create" } | { mode: "edit"; provider: OAuthProviderOutput }
  >();
  const [deleting, setDeleting] = createSignal<OAuthProviderOutput>();
  const [togglingId, setTogglingId] = createSignal<string>();

  async function toggleEnabled(item: OAuthProviderOutput) {
    if (togglingId()) return;
    setTogglingId(item.id);
    try {
      const nextEnabled = !item.enabled;
      if (nextEnabled) await enableOAuthProvider(item.id);
      else await disableOAuthProvider(item.id);
      appQueryClient.setQueryData<OAuthProviderOutput[]>(
        oauthKeys.project(props.projectId),
        (prev) =>
          prev?.map((entry) =>
            entry.id === item.id ? { ...entry, enabled: nextEnabled } : entry,
          ) ?? [],
      );
      toast.success(
        nextEnabled ? "OAuth provider enabled." : "OAuth provider disabled.",
      );
    } catch (err) {
      toast.error(
        httpMessage(err) ?? "Could not update OAuth provider status.",
      );
    } finally {
      setTogglingId(undefined);
    }
  }

  return (
    <>
      <Panel query={query}>
        {(items) => {
          const configured = () => items().map((item) => item.provider);
          const canAdd = () =>
            SUPPORTED_OAUTH_PROVIDERS.some(
              (supported) => !configured().includes(supported.value),
            );
          return (
            <Records
              title="OAuth"
              tableClass="max-[681px]:[&_:is(td,th):is(:nth-child(2),:nth-child(3))]:hidden"
              data={items()}
              createAction={
                canAdd()
                  ? {
                      label: "Configure provider",
                      onClick: () => setDialog({ mode: "create" }),
                    }
                  : undefined
              }
              emptyTitle="No OAuth providers"
              empty="Configure Google or GitHub to allow social sign-in for this project."
              filterFields={["provider", "client_id", "callback_url"]}
              sortFields={[
                {
                  key: "provider",
                  label: "Provider",
                  ascLabel: "A to Z",
                  descLabel: "Z to A",
                },
                { key: "client_id", label: "Client ID" },
                { key: "enabled", label: "Status" },
              ]}
              columns={[
                {
                  id: "provider",
                  header: "Provider",
                  class: "font-medium",
                  cell: (item) => (
                    <div class="min-w-0">
                      <span class="capitalize">{item.provider}</span>
                      <p class="hidden max-[681px]:block truncate font-mono text-xs font-normal text-muted-foreground">
                        {item.client_id}
                      </p>
                    </div>
                  ),
                },
                {
                  id: "client_id",
                  header: "Client ID",
                  class: "max-w-56",
                  cell: (item) => (
                    <span class="inline-flex max-w-full items-center gap-1.5">
                      <code class="truncate font-mono text-xs text-muted-foreground">
                        {item.client_id}
                      </code>
                      <CopyButton
                        text={item.client_id}
                        label="Copy client ID"
                        copiedLabel="Copied"
                      />
                    </span>
                  ),
                },
                {
                  id: "callback_url",
                  header: "Callback URL",
                  class: "break-all text-muted-foreground",
                  cell: (item) => item.callback_url || "—",
                },
                {
                  id: "status",
                  header: "Status",
                  cell: (item) => (
                    <Badge variant={item.enabled ? "success" : "secondary"}>
                      {item.enabled ? "Enabled" : "Disabled"}
                    </Badge>
                  ),
                },
                {
                  id: "actions",
                  header: "",
                  class: "w-px whitespace-nowrap text-right",
                  cell: (item) => (
                    <div class="inline-flex items-center justify-end gap-1">
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label={
                          item.enabled
                            ? `Disable ${item.provider}`
                            : `Enable ${item.provider}`
                        }
                        disabled={togglingId() === item.id}
                        onClick={() => void toggleEnabled(item)}
                      >
                        <Power class="size-4" aria-hidden="true" />
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label={`Edit ${item.provider}`}
                        onClick={() =>
                          setDialog({ mode: "edit", provider: item })
                        }
                      >
                        <Pencil class="size-4" aria-hidden="true" />
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label={`Remove ${item.provider}`}
                        class="text-destructive hover:text-destructive"
                        onClick={() => setDeleting(item)}
                      >
                        <Trash2 class="size-4" aria-hidden="true" />
                      </Button>
                    </div>
                  ),
                },
              ]}
            />
          );
        }}
      </Panel>

      <Show keyed when={dialog()}>
        {(state) => (
          <OAuthProviderDialog
            projectId={props.projectId}
            editing={state.mode === "edit" ? state.provider : undefined}
            configuredProviders={(query().data ?? []).map(
              (item) => item.provider,
            )}
            close={() => setDialog(undefined)}
          />
        )}
      </Show>

      <Show keyed when={deleting()}>
        {(provider) => (
          <DeleteOAuthProviderDialog
            projectId={props.projectId}
            provider={provider}
            close={() => setDeleting(undefined)}
          />
        )}
      </Show>
    </>
  );
}

import {
  getProjectProfileSchema,
  listAPIKeys,
  listEmailTemplates,
  listProjectOAuthProviders,
} from "@trieoh/identityx-api";
import { Dialog, Button } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";

import { Records, date } from "@/features/admin/shell/Records";
import { httpStatus, PanelError } from "@/features/admin/shell/errors";
import { projectItems } from "@/features/projects/navigation";

export interface Resource {
  name: string;
  detail: string;
  status: string;
  content?: string;
}
const resourceLoaders: Record<
  string,
  (id: string, signal: AbortSignal) => Promise<Resource[]>
> = {
  "api-keys": async (id, signal) => {
    const result = await listAPIKeys(id, { signal });
    if (result.status !== 200) throw result;
    return (result.data.items ?? []).map((item) => ({
      name: item.name,
      detail: item.display_prefix,
      status: item.revoked_at
        ? "Revoked"
        : item.expires_at && Date.parse(item.expires_at) <= Date.now()
          ? "Expired"
          : "Active",
    }));
  },
  oauth: async (id, signal) => {
    const result = await listProjectOAuthProviders(id, { signal });
    if (result.status !== 200) throw result;
    return (result.data.items ?? []).map((item) => ({
      name: item.provider,
      detail: item.callback_url || "—",
      status: item.enabled ? "Enabled" : "Disabled",
    }));
  },
  emails: async (id, signal) => {
    const result = await listEmailTemplates(id, { signal });
    if (result.status !== 200) throw result;
    return (result.data.items ?? []).map((item) => ({
      name: item.kind.replaceAll("_", " "),
      detail: item.subject,
      status: item.source,
      content: item.body,
    }));
  },
  profiles: async (id, signal) => {
    const result = await getProjectProfileSchema(id, { signal });
    if (result.status !== 200) throw result;
    const item = result.data;
    return [
      {
        name: "Schema v" + item.version,
        detail: date(item.updated_at),
        status: item.active ? "Active" : "Inactive",
        content: JSON.stringify(item.schema, null, 2),
      },
    ];
  },
};

export async function loadResources(
  id: string,
  section: string,
  signal: AbortSignal,
): Promise<Resource[]> {
  try {
    const loader = resourceLoaders[section];
    if (!loader) throw new Error("Unknown project section");
    return await loader(id, signal);
  } catch (error) {
    const status = httpStatus(error);
    if (section === "profiles" && status === 404) return [];
    if (section === "api-keys") {
      if (status === 403)
        throw new PanelError(
          "Only project owners and admins can view API keys.",
        );
      if (status === 405)
        throw new PanelError(
          "This IdentityX server does not support listing API keys. Update the server and retry.",
        );
      if (status && status >= 500)
        throw new PanelError("The server could not load API keys.");
      throw new PanelError("Could not load API keys.");
    }
    throw error;
  }
}
export function Resources(props: {
  onCreate?: () => void;
  items: Resource[];
  section: string;
}) {
  const [selected, select] = createSignal<Resource>();
  const labels: Record<string, string> = {
    "api-keys": "Prefix",
    oauth: "Callback URL",
    emails: "Subject",
    profiles: "Updated",
  };
  return (
    <>
      <Records
        createAction={
          props.onCreate
            ? { label: "New API key", onClick: props.onCreate }
            : undefined
        }
        title={
          projectItems.find((item) => item.id === props.section)?.label ?? ""
        }
        data={props.items}
        emptyTitle={
          props.section === "profiles" ? "No profile schema" : undefined
        }
        empty={
          props.section === "profiles"
            ? "This project has no custom schema for actor profiles."
            : undefined
        }
        filterFields={["name", "detail", "status"]}
        sortFields={
          props.section === "profiles"
            ? undefined
            : [
                {
                  key: "name",
                  label: "Name",
                  ascLabel: "A to Z",
                  descLabel: "Z to A",
                },
                { key: "detail", label: labels[props.section] },
                {
                  key: "status",
                  label: props.section === "emails" ? "Source" : "Status",
                },
              ]
        }
        columns={[
          {
            id: "name",
            header: "Name",
            cell: (item) =>
              item.content !== undefined ? (
                <Button
                  variant="link"
                  class="h-auto whitespace-normal p-0 text-left capitalize"
                  onClick={() => select(item)}
                >
                  {item.name}
                </Button>
              ) : (
                item.name
              ),
          },
          {
            id: "detail",
            header: labels[props.section],
            class: "break-all text-muted-foreground",
            cell: (item) => item.detail,
          },
          {
            id: "status",
            header: props.section === "emails" ? "Source" : "Status",
            class: "capitalize",
            cell: (item) => item.status,
          },
        ]}
      />
      <Show keyed when={selected()}>
        {(item) => (
          <Dialog
            open
            title={item.name}
            onOpenChange={(open) => {
              if (!open) select(undefined);
            }}
          >
            <pre class="whitespace-pre-wrap break-all font-mono text-xs">
              {item.content}
            </pre>
          </Dialog>
        )}
      </Show>
    </>
  );
}

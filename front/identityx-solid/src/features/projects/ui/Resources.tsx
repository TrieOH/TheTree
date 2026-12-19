import { Button, Dialog } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import { Records } from "@/features/admin/shell/Records";
import type { Resource } from "@/features/projects/api/resources";
import { projectItems } from "@/features/projects/navigation";

const labels: Record<string, string> = {
  emails: "Subject",
  profiles: "Updated",
};

export function Resources(props: {
  onCreate?: () => void;
  items: Resource[];
  section: string;
}) {
  const [selected, select] = createSignal<Resource>();
  return (
    <>
      <Records
        createAction={
          props.onCreate
            ? { label: "New item", onClick: props.onCreate }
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

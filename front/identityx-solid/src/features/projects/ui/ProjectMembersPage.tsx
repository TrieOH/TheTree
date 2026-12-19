import { useQuery } from "@trieoh/front-core-solid";
import { createSignal, Show } from "solid-js";
import { Members } from "@/features/admin/shell/Members";
import { Panel } from "@/features/admin/shell/Panel";
import { AddMemberDialog } from "@/features/organizations/ui/AddMemberDialog";
import { projectKeys, projectMembersQueryOptions } from "../api";
import { appQueryClient } from "@/shared/lib/query-client";

export function ProjectMembersPage(props: {
  projectId: string;
  organizationId?: string;
}) {
  const [creating, setCreating] = createSignal(false);
  const query = useQuery(() =>
    projectMembersQueryOptions(props.projectId, props.organizationId),
  );

  return (
    <>
      <Panel query={query}>
        {(items) => (
          <Members
            projectId={props.projectId}
            organizationId={props.organizationId}
            onAdd={() => setCreating(true)}
            data={items()}
          />
        )}
      </Panel>
      <Show keyed when={creating() && props.projectId}>
        {(projectId) => (
          <AddMemberDialog
            projectId={projectId}
            organizationId={props.organizationId}
            close={() => setCreating(false)}
            added={() => {
              setCreating(false);
              void appQueryClient.invalidateQueries({
                queryKey: projectKeys.members(props.projectId),
              });
            }}
          />
        )}
      </Show>
    </>
  );
}

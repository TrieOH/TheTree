import { useQuery } from "@trieoh/front-core-solid";
import { createSignal, Show } from "solid-js";
import { Members } from "@/features/admin/shell/Members";
import { Panel } from "@/features/admin/shell/Panel";
import { AddMemberDialog } from "@/features/organizations/ui/AddMemberDialog";
import { appQueryClient } from "@/shared/lib/query-client";
import { projectKeys, projectMembersQueryOptions } from "../api";

export function ProjectMembersPage(props: { projectId: string }) {
  const [creating, setCreating] = createSignal(false);
  const query = useQuery(() => projectMembersQueryOptions(props.projectId));

  return (
    <>
      <Panel query={query}>
        {(items) => (
          <Members
            projectId={props.projectId}
            onAdd={() => setCreating(true)}
            data={items()}
          />
        )}
      </Panel>
      <Show keyed when={creating() && props.projectId}>
        {(projectId) => (
          <AddMemberDialog
            projectId={projectId}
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

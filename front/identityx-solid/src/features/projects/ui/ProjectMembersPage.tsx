import { useSearch } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import { createSignal, Show } from "solid-js";
import { Members } from "@/features/admin/shell/Members";
import { Panel } from "@/features/admin/shell/Panel";
import { AddMemberDialog } from "@/features/organizations/ui/AddMemberDialog";

import { scopedProjectsQueryOptions, projectMembersQueryOptions } from "../api";

export function ProjectMembersPage(props: { projectId: string }) {
  const search = useSearch({ strict: false });
  const projects = useQuery(() => scopedProjectsQueryOptions(search().org));
  const [creating, setCreating] = createSignal(false);
  const query = useQuery(() => projectMembersQueryOptions(props.projectId));

  return (
    <>
      <Panel query={query}>
        {(items) => (
          <Members
            ownerId={
              projects().data?.find((p) => p.id === props.projectId)?.owner_id
            }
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
            }}
          />
        )}
      </Show>
    </>
  );
}

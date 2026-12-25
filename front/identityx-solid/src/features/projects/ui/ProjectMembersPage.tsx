import { useSearch } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import { createSignal, Show } from "solid-js";
import { Members } from "@/features/admin/shell/Members";
import { Panel } from "@/features/admin/shell/Panel";
import { AddMemberDialog } from "@/features/organizations/ui/AddMemberDialog";

import { projectMembersQueryOptions, projectQueryOptions } from "../api";

export function ProjectMembersPage(props: { projectId: string }) {
  const search = useSearch({ strict: false });
  const project = useQuery(() =>
    projectQueryOptions(props.projectId, search().org),
  );
  const [creating, setCreating] = createSignal(false);
  const query = useQuery(() => projectMembersQueryOptions(props.projectId));

  return (
    <>
      <Panel query={project} what="this project">
        {(current) => (
          <Panel query={query} what="members">
            {(items) => (
              <Members
                ownerId={current().owner_id}
                projectId={props.projectId}
                onAdd={() => setCreating(true)}
                data={items()}
              />
            )}
          </Panel>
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

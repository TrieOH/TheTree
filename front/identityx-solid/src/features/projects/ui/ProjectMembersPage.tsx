import { useSearch } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import { Members } from "@/features/admin/shell/Members";
import { Panel } from "@/features/admin/shell/Panel";

import { projectMembersQueryOptions, projectQueryOptions } from "../api";

export function ProjectMembersPage(props: { projectId: string }) {
  const search = useSearch({ strict: false });
  const project = useQuery(() =>
    projectQueryOptions(props.projectId, search().org),
  );
  const query = useQuery(() => projectMembersQueryOptions(props.projectId));

  return (
    <Panel query={project} what="this project">
      {(current) => (
        <Panel query={query} what="members">
          {(items) => (
            <Members
              ownerId={current().owner_id}
              projectId={props.projectId}
              data={items()}
            />
          )}
        </Panel>
      )}
    </Panel>
  );
}

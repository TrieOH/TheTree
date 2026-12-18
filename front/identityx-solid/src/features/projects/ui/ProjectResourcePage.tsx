import { useQuery } from "@trieoh/front-core-solid";
import { createSignal, Show } from "solid-js";
import { Panel } from "@/features/admin/shell/Panel";
import { projectKeys, projectResourcesQueryOptions } from "../api";
import { appQueryClient } from "@/shared/lib/query-client";
import { CreateAccessDialog } from "./CreateAccessDialog";
import { Resources } from "./Resources";

export function ProjectResourcePage(props: {
  projectId: string;
  section: string;
}) {
  const [creating, setCreating] = createSignal(false);
  const query = useQuery(() =>
    projectResourcesQueryOptions(props.projectId, props.section),
  );

  return (
    <>
      <Panel query={query}>
        {(items) => (
          <Resources
            onCreate={
              props.section === "api-keys" ? () => setCreating(true) : undefined
            }
            section={props.section}
            items={items()}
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
                queryKey: projectKeys.resources(props.projectId, props.section),
              })
            }
          />
        )}
      </Show>
    </>
  );
}

import { useQuery } from "@trieoh/front-core-solid";
import { createMemo, createSignal, Show } from "solid-js";
import { Panel } from "@/features/admin/shell/Panel";
import { projectProfilesBatchQueryOptions } from "@/features/profiles/api/schema";
import { projectActorsQueryOptions } from "../api";
import { humanActorIds } from "../model/actor";
import { Actors } from "./Actors";
import { CreateActorDialog } from "./CreateActorDialog";

export function ProjectActorsPage(props: { projectId: string }) {
  const [creating, setCreating] = createSignal(false);
  const query = useQuery(() => projectActorsQueryOptions(props.projectId));
  const people = createMemo(() => humanActorIds(query().data));
  const profilesQuery = useQuery(() => ({
    ...projectProfilesBatchQueryOptions(props.projectId, people()),
    enabled: people().length > 0,
  }));

  return (
    <>
      <Panel query={query} what="actors">
        {(items) => (
          <Actors
            projectId={props.projectId}
            onCreate={() => setCreating(true)}
            items={items()}
            profiles={profilesQuery().data}
          />
        )}
      </Panel>
      <Show keyed when={creating() && props.projectId}>
        {(projectId) => (
          <CreateActorDialog
            projectId={projectId}
            close={() => setCreating(false)}
          />
        )}
      </Show>
    </>
  );
}

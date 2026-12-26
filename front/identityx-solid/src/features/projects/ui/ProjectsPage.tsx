import { useQuery } from "@trieoh/front-core-solid";
import { Directory } from "@/features/admin/directory/Directory";
import { Panel } from "@/features/admin/shell/Panel";
import { projectsQueryOptions } from "../api";

export function ProjectsPage() {
  const query = useQuery(() => projectsQueryOptions());

  return (
    <Panel query={query} what="your projects">
      {(items) => <Directory kind="project" items={items()} />}
    </Panel>
  );
}

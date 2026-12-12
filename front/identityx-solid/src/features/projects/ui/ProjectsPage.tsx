import { useQuery, useQueryClient } from "@trieoh/front-core-solid";
import { Directory } from "@/features/admin/directory/Directory";
import { useAdminShell } from "@/features/admin/shell/AdminShell";
import { Panel } from "@/features/admin/shell/Panel";
import { projectKeys, projectsQueryOptions } from "../api";

export function ProjectsPage() {
  useAdminShell(() => ({ activeId: "projects" }));
  const queryClient = useQueryClient();
  const query = useQuery(() => projectsQueryOptions());

  const reload = () => {
    void queryClient.invalidateQueries({ queryKey: projectKeys.lists() });
  };

  return (
    <Panel query={query}>
      {(items) => <Directory kind="project" items={items()} reload={reload} />}
    </Panel>
  );
}

import { useQuery, useQueryClient } from "@trieoh/front-core-solid";
import { DirectoryPage } from "@/features/admin/directory/Directory";
import { useAdminShell } from "@/features/admin/shell/AdminShell";
import { projectKeys, projectsQueryOptions } from "../api";

export function ProjectsPage() {
  useAdminShell(() => ({ activeId: "projects" }));
  const queryClient = useQueryClient();
  const query = useQuery(() => projectsQueryOptions());

  const reload = () => {
    void queryClient.invalidateQueries({ queryKey: projectKeys.lists() });
  };

  return <DirectoryPage kind="project" query={query} reload={reload} />;
}

import { useQuery } from "@trieoh/front-core-solid";
import { DirectoryPage } from "@/features/admin/directory/Directory";
import { projectsQueryOptions } from "../api";

export function ProjectsPage() {
  const query = useQuery(() => projectsQueryOptions());

  return <DirectoryPage kind="project" query={query} />;
}

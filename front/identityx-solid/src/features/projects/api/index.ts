import { listProjects } from "@trieoh/identityx-api";
import type { Project } from "@trieoh/identityx-api/schemas";
import { projectKeys } from "./query-keys";

export { projectKeys };

export function projectsQueryOptions() {
  return {
    queryKey: projectKeys.lists(),
    queryFn: async ({ signal }: { signal: AbortSignal }): Promise<Project[]> => {
      const result = await listProjects({ signal });
      if (result.status !== 200) throw new Error("Could not load projects.");
      return result.data.items;
    },
  };
}

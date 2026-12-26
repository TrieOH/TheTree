import { useQuery } from "@trieoh/front-core-solid";
import { createMemo, type Accessor } from "solid-js";
import { organizationsQueryOptions } from "@/features/organizations/api";
import { projectQueryOptions, scopedProjectsQueryOptions } from "@/features/projects/api";

export function useConsoleWorkspace(
  projectId: Accessor<string | undefined>,
  routeOrgId: Accessor<string | undefined>,
) {
  const organizations = useQuery(organizationsQueryOptions);
  const project = useQuery(() => ({
    ...projectQueryOptions(projectId() ?? "", routeOrgId()),
    enabled: Boolean(projectId()),
  }));
  const orgId = () => routeOrgId() ?? project().data?.organization_id ?? undefined;
  // A direct project link may not yet tell us which workspace owns it.
  const projects = useQuery(() => ({
    ...scopedProjectsQueryOptions(orgId()),
    enabled: Boolean(projectId() && (routeOrgId() || project().data)),
  }));

  return createMemo(() => {
    const id = projectId();
    const organizationId = orgId();
    const organization = organizations().data?.find((org) => org.id === organizationId)?.name;
    const workspace = { organizationId, organization };
    if (!id) return { ...workspace, loading: Boolean(organizationId) && organizations().isPending };
    return {
      ...workspace,
      projectId: id,
      project: project().data,
      loading: project().isPending,
      projects: projects().data,
    };
  });
}

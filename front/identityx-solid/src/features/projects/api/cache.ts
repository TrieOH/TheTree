import type { QueryClient } from "@trieoh/front-core-solid";
import type { Project } from "@trieoh/identityx-api/schemas";
import { organizationKeys } from "@/features/organizations/api/query-keys";
import { projectKeys } from "./query-keys";

function upsertProject(projects: Project[] | undefined, project: Project) {
  if (!projects) return projects;
  const index = projects.findIndex((item) => item.id === project.id);
  return index < 0
    ? [...projects, project]
    : projects.map((item) =>
        item.id === project.id ? { ...item, ...project } : item,
      );
}

export function syncProjectCaches(
  queryClient: QueryClient,
  project: Project,
  organizationId?: string,
) {
  queryClient.setQueryData(projectKeys.detail(project.id), project);
  const orgId = project.organization_id ?? organizationId;
  queryClient.setQueryData<Project[]>(projectKeys.lists(), (projects) => {
    if (!orgId) return upsertProject(projects, project);
    return projects?.map((item) => (item.id === project.id ? project : item));
  });
  if (orgId) {
    queryClient.setQueryData<Project[]>(
      organizationKeys.projects(orgId),
      (prev) => upsertProject(prev, project),
    );
  }
}

export function removeProjectFromCaches(
  queryClient: QueryClient,
  projectId: string,
  organizationId?: string | null,
) {
  const removeProject = (projects: Project[] | undefined) =>
    projects?.filter((item) => item.id !== projectId);

  queryClient.removeQueries({ queryKey: projectKeys.detail(projectId) });
  queryClient.setQueriesData<Project[]>(
    { queryKey: projectKeys.lists() },
    removeProject,
  );
  if (organizationId) {
    queryClient.setQueryData<Project[]>(
      organizationKeys.projects(organizationId),
      removeProject,
    );
  }
}

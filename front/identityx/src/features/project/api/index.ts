import { queryOptions } from "@tanstack/react-query";
import { createClientOnlyFn } from "@tanstack/react-start";
import { orvalData, orvalItems } from "@trieoh/api-client";
import {
  addProjectMember,
  createProject,
  listProjectMembers,
  listProjects,
  removeProjectMember,
} from "@trieoh/identityx-api";
import type {
  MemberAddToProjectI,
  ProjectCreateI,
  ProjectI,
  ProjectMemberI,
} from "../model";

/**
 * Creates a new project on the server.
 * @param projectData - The data for the new project.
 * @param orgId - The organization ID to which the project belongs (optional).
 * @returns A promise that resolves to the API response containing the newly created project.
 */
export const createProjectFn = createClientOnlyFn(
  (projectData: ProjectCreateI, orgId?: string) =>
    createProject({ ...projectData, organization_id: orgId }).then(
      orvalData<ProjectI>,
    ),
);

/**
 * Fetches all projects from the server.
 * @param orgId - The organization ID to filter projects by (optional).
 * @returns A promise that resolves to an array of ProjectI objects.
 */
export const getProjectsFn = createClientOnlyFn(async (orgId?: string) =>
  listProjects(orgId ? { organization_id: orgId } : undefined).then(
    orvalItems<ProjectI>,
  ),
);

/**
 * Query options for fetching projects, compatible with React Query's useQuery hook.
 * @param orgId - The organization ID to filter projects by (optional).
 * @returns An object containing the query key and query function for fetching projects.
 */
export const allProjectsQueryOptions = (orgId?: string) => {
  return queryOptions({
    queryKey: ["organizations", orgId, "projects"],
    queryFn: () => getProjectsFn(orgId),
  });
};

// Members

/**
 * Adds a new member to a project on the server.
 * @param project_id - The ID of the project to add the member to.
 * @param memberData - The data for the new member.
 * @returns A promise that resolves once the member is added.
 */
export const addMemberToProjectFn = createClientOnlyFn(
  (project_id: string, memberData: MemberAddToProjectI) =>
    addProjectMember(project_id, memberData).then(orvalData<void>),
);

/**
 * Removes a member from a project on the server.
 * @param project_id - The ID of the project to remove the member from.
 * @param actor_email - The email of the user to remove from the project.
 * @returns A promise that resolves once the member is removed.
 */
export const removeMemberFromProjectFn = createClientOnlyFn(
  (project_id: string, actor_email: string) =>
    removeProjectMember(project_id, { actor_email }).then(orvalData<void>),
);

/**
 * Fetches a project's members from the server. For an organization's
 * project, the organization's members come back too, marked `inherited`.
 * @param project_id - The ID of the project to fetch members for.
 * @returns A promise that resolves to an array of project members objects.
 */
export const getAllProjectMembersFn = createClientOnlyFn((project_id: string) =>
  listProjectMembers(project_id).then(orvalItems<ProjectMemberI>),
);

/**
 * Query options for fetching all Project Members, using TanStack Query.
 * @param project_id - The ID of the project to fetch members for.
 * @returns An object containing the query key and query function for fetching all Project Members.
 */
export const allProjectMembersQueryOptions = (project_id: string) => {
  return queryOptions({
    queryKey: ["projects", project_id, "members"],
    queryFn: () => getAllProjectMembersFn(project_id),
  });
};

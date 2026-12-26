import type { QueryClient } from "@trieoh/front-core-solid";
import { profileKeys } from "@/features/profiles/api/query-keys";
import type { Project, TransferredProject } from "@trieoh/identityx-api/schemas";
import { organizationKeys } from "@/features/organizations/api/query-keys";
import { projectKeys } from "./query-keys";

function upsertProject(projects: Project[] | undefined, project: Project) {
  if (!projects) return projects;
  const index = projects.findIndex((item) => item.id === project.id);
  if (index < 0) return [...projects, project];
  const updated = projects.slice();
  updated[index] = { ...projects[index], ...project };
  return updated;
}

export function refreshVerification(client: QueryClient, projectId: string) {
  return client.invalidateQueries({
    queryKey: projectKeys.verification(projectId),
    exact: true,
  });
}

function verificationChanged(previous: Project, next: Project) {
  return (
    previous.domain !== next.domain ||
    previous.domain_verified_at !== next.domain_verified_at ||
    previous.support_email !== next.support_email ||
    previous.support_email_confirmed_at !== next.support_email_confirmed_at ||
    Boolean(previous.data_protection_contact) !== Boolean(next.data_protection_contact)
  );
}

export function syncProjectCaches(
  queryClient: QueryClient,
  project: Project,
  organizationId?: string,
) {
  const detail = projectKeys.detail(project.id);
  const previous = queryClient.getQueryData<Project>(detail);
  queryClient.setQueryData(detail, project);
  if (!previous || verificationChanged(previous, project)) {
    void refreshVerification(queryClient, project.id);
  }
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

export async function syncPendingTransfer(
  client: QueryClient,
  projectId: string,
  pending: TransferredProject["pending_transfer"],
) {
  const queryKey = projectKeys.transfer(projectId);
  await client.cancelQueries({ queryKey, exact: true });
  client.setQueryData(queryKey, pending);
}

async function syncOrganizationProjects(
  client: QueryClient,
  organizationId: string,
  project: TransferredProject,
) {
  const queryKey = organizationKeys.projects(organizationId);
  await client.cancelQueries({ queryKey, exact: true });
  client.setQueryData<Project[]>(queryKey, (items) => {
    if (organizationId === project.organization_id) return upsertProject(items, project);
    return items?.filter((item) => item.id !== project.id);
  });
}

export async function syncTransferredProject(
  client: QueryClient,
  previous: Project,
  updated: TransferredProject,
) {
  const id = previous.id;
  await syncPendingTransfer(client, id, updated.pending_transfer);
  if (updated.pending_transfer) return;

  const detail = projectKeys.detail(id);
  const changedOwner = previous.owner_id !== updated.owner_id;
  const affected = [
    detail,
    projectKeys.lists(),
    projectKeys.members(id),
    profileKeys.accessibleProjectIds(),
    ...(changedOwner ? [projectKeys.verification(id)] : []),
  ];
  if (changedOwner) {
    client.removeQueries({ queryKey: projectKeys.legalIdentity(id), exact: true });
  }

  const organizations = new Set([previous.organization_id, updated.organization_id]);
  const updates = affected.map((queryKey) =>
    client.cancelQueries({ queryKey, exact: true }),
  );
  for (const org of organizations) {
    if (org) updates.push(syncOrganizationProjects(client, org, updated));
  }
  await Promise.all(updates);
  client.setQueryData(detail, updated);

  // The caller navigates away after handover and may no longer have access.
  await Promise.all(affected.map((queryKey) =>
    client.invalidateQueries({ queryKey, exact: true, refetchType: "none" }),
  ));
}

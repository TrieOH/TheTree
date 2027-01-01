import {
  listMyNotificationsQuery,
  listOrganizationInvitationsQuery,
  listProjectInvitationsQuery,
} from "@gen/queries";

export const INBOX_PAGE_SIZE = 10;

export const notificationKeys = {
  all: listMyNotificationsQuery.queryKey,
  page: (offset: number) =>
    listMyNotificationsQuery({ offset, limit: INBOX_PAGE_SIZE }).queryKey,
};

export const invitationKeys = {
  all: ["identityx", "invitations"] as const,
  scope: (organizationId?: string, projectId?: string) =>
    projectId
      ? listProjectInvitationsQuery(projectId).queryKey
      : organizationId
        ? listOrganizationInvitationsQuery(organizationId).queryKey
        : (["identityx", "invitations", organizationId, projectId] as const),
};

export const notificationKeys = {
  all: ["notifications"] as const,
  page: (offset: number) => [...notificationKeys.all, offset] as const,
};

export const invitationKeys = {
  all: ["invitations"] as const,
  scope: (organizationId?: string, projectId?: string) =>
    [...invitationKeys.all, organizationId, projectId] as const,
};

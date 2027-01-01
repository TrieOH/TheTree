import { listProjectOAuthProvidersQuery } from "@gen/queries";

export const oauthKeys = {
  all: listProjectOAuthProvidersQuery.queryKey,
  project: (projectId: string) =>
    listProjectOAuthProvidersQuery(projectId).queryKey,
};

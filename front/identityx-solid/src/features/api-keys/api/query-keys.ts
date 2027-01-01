import { listAPIKeysQuery } from "@gen/queries";

export const apiKeyKeys = {
  all: listAPIKeysQuery.queryKey,
  project: (projectId: string) => listAPIKeysQuery(projectId).queryKey,
};

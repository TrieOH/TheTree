import { listEmailTemplatesQuery } from "@gen/queries";

export const emailKeys = {
  all: listEmailTemplatesQuery.queryKey,
  project: (projectId: string) => listEmailTemplatesQuery(projectId).queryKey,
};

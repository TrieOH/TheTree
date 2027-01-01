import { listProjectOAuthProvidersQuery } from "@gen/queries";
import { oauthKeys } from "./query-keys";

export { oauthKeys };

export function projectOAuthProvidersQueryOptions(projectId: string) {
  return listProjectOAuthProvidersQuery(projectId);
}

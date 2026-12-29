import { listOrganizationsQuery, listWalletsQuery } from "@gen/queries";
import { oldestFirst } from "@/shared/lib/cached-list";

const organizations = listOrganizationsQuery();
export const organizationsQuery = {
  ...organizations,
  queryFn: async () => oldestFirst(await organizations.queryFn()),
};

/** The wallets of an organization, or the person's own. */
export function walletsQuery(org?: string) {
  const wallets = listWalletsQuery({ organization_id: org });
  return {
    ...wallets,
    queryFn: async () => oldestFirst(await wallets.queryFn()),
  };
}

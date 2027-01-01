import { listOrganizationsQuery, listWalletsQuery } from "@gen/queries";
import { oldestFirst } from "@/shared/lib/cached-list";
import type { Signal } from "@/shared/lib/queries";

const organizations = listOrganizationsQuery();
export const organizationsQuery = {
  ...organizations,
  queryFn: async (context?: Signal) =>
    oldestFirst(await organizations.queryFn(context)),
};

/** The wallets of an organization, or the person's own. */
export function walletsQuery(org?: string) {
  const wallets = listWalletsQuery({ organization_id: org });
  return {
    ...wallets,
    queryFn: async (context?: Signal) =>
      oldestFirst(await wallets.queryFn(context)),
  };
}

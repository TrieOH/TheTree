import { listOrganizations, listWallets } from "@trieoh/payssage-api";
import { itemsOf, type Signal } from "@/shared/lib/api-response";
import { oldestFirst } from "@/shared/lib/cached-list";
import { organizationKeys, walletKeys } from "@/shared/lib/query-keys";

export const organizationsQueryOptions = (actorId?: string) => ({
  queryKey: organizationKeys.list(actorId),
  queryFn: async ({ signal }: Signal) =>
    oldestFirst(await itemsOf(listOrganizations(undefined, { signal }))),
});

export const walletsQueryOptions = (actorId?: string, org?: string) => ({
  queryKey: walletKeys.list(actorId, org),
  queryFn: async ({ signal }: Signal) =>
    oldestFirst(
      await itemsOf(listWallets({ organization_id: org }, { signal })),
    ),
});

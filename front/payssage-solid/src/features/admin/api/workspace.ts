import { listOrganizations, listWallets } from "@trieoh/payssage-api";
import { assertDataResponse } from "@/shared/lib/api-response";
import { organizationKeys, walletKeys } from "@/shared/lib/query-keys";

export function organizationsQueryOptions(actorId?: string) {
  return {
    queryKey: organizationKeys.list(actorId),
    queryFn: async ({ signal }: { signal: AbortSignal }) => {
      const result = await listOrganizations(undefined, { signal });
      assertDataResponse(result);
      return result.data.items;
    },
  };
}

export function walletsQueryOptions(actorId?: string, org?: string) {
  return {
    queryKey: walletKeys.list(actorId, org),
    queryFn: async ({ signal }: { signal: AbortSignal }) => {
      const result = await listWallets({ organization_id: org }, { signal });
      assertDataResponse(result);
      return result.data.items;
    },
  };
}

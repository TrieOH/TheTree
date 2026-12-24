import { assertDataResponse } from "@/shared/lib/api-response";
import { createOrganization } from "@trieoh/identityx-api";
import { appQueryClient } from "@/shared/lib/query-client";
import { organizationKeys } from "./query-keys";

export async function createDirectoryOrganization(
  input: Parameters<typeof createOrganization>[0],
) {
  const result = await createOrganization(input);
  assertDataResponse(result);
  appQueryClient.setQueryData(
    organizationKeys.detail(result.data.id),
    result.data,
  );
}

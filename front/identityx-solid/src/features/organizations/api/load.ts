import { actorProfilesQueryOptions } from "@/features/profiles/api";
import { appQueryClient } from "@/shared/lib/query-client";
import { loadQueries } from "@/shared/lib/route-data";
import {
  organizationMembersQueryOptions,
  organizationProjectsQueryOptions,
  organizationQueryOptions,
  organizationsQueryOptions,
} from "./index";

/** Everything the organization page shows when it opens, its owner included. */
export async function loadOrganization(organizationId: string) {
  const organization = organizationQueryOptions(organizationId);

  async function loadOwner() {
    await loadQueries(appQueryClient, [organization]);
    const ownerId = appQueryClient.getQueryData<{ owner_id?: string }>(
      organization.queryKey,
    )?.owner_id;
    if (ownerId)
      await loadQueries(appQueryClient, [actorProfilesQueryOptions([ownerId])]);
  }

  await Promise.all([
    loadOwner(),
    loadQueries(appQueryClient, [
      organizationsQueryOptions(),
      organizationProjectsQueryOptions(organizationId),
      organizationMembersQueryOptions(organizationId),
    ]),
  ]);
}

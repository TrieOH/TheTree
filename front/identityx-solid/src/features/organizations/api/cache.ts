import type { QueryClient } from "@trieoh/front-core-solid";
import type { Organization } from "@trieoh/identityx-api/schemas";
import { profileKeys } from "@/features/profiles/api";
import { organizationsQueryOptions } from "./index";
import { organizationKeys } from "./query-keys";

type OrganizationListItem = Organization & { role?: string };

export function addOrganizationToCaches(
  queryClient: QueryClient,
  org: OrganizationListItem,
) {
  queryClient.setQueryData<Organization>(organizationKeys.detail(org.id), org);
  queryClient.setQueryData<OrganizationListItem[]>(
    organizationsQueryOptions().queryKey,
    (prev) => (prev ? [...prev, org] : [org]),
  );
}

export function syncOrganizationCaches(
  queryClient: QueryClient,
  org: Organization,
) {
  queryClient.setQueryData<Organization>(organizationKeys.detail(org.id), org);
  queryClient.setQueryData<OrganizationListItem[]>(
    organizationsQueryOptions().queryKey,
    (prev) =>
      prev?.map((item) => (item.id === org.id ? { ...item, ...org } : item)),
  );
  void queryClient.invalidateQueries({
    queryKey: profileKeys.publicProfiles(true),
  });
}

export function syncOrganizationProfileCache(
  queryClient: QueryClient,
  slug: string,
  profile: Record<string, unknown>,
) {
  queryClient.setQueryData(organizationKeys.profile(slug), profile);
  void queryClient.invalidateQueries({
    queryKey: profileKeys.publicProfile(true, slug),
  });
}

export function removeOrganizationFromCaches(
  queryClient: QueryClient,
  orgId: string,
) {
  queryClient.removeQueries({ queryKey: organizationKeys.detail(orgId) });
  queryClient.setQueryData<OrganizationListItem[]>(
    organizationsQueryOptions().queryKey,
    (prev) => prev?.filter((item) => item.id !== orgId),
  );
}

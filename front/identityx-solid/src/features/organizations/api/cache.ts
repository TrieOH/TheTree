import type { QueryClient } from "@trieoh/front-core-solid";
import type {
  MyOrganization,
  Organization,
} from "@trieoh/identityx-api/schemas";
import { profileKeys } from "@/features/profiles/api";
import { organizationKeys } from "./query-keys";

export function syncOrganizationCaches(
  queryClient: QueryClient,
  org: Organization,
) {
  const detail = organizationKeys.detail(org.id);
  const previous = queryClient.getQueryData<Organization>(detail);
  queryClient.setQueryData(detail, org);
  queryClient.setQueryData<MyOrganization[]>(organizationKeys.lists(), (prev) =>
    prev?.map((item) => (item.id === org.id ? { ...item, ...org } : item)),
  );
  for (const slug of new Set([previous?.slug, org.slug])) {
    if (slug)
      void queryClient.invalidateQueries({
        queryKey: profileKeys.publicProfile(true, slug),
      });
  }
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
  queryClient.setQueryData<MyOrganization[]>(organizationKeys.lists(), (prev) =>
    prev?.filter((item) => item.id !== orgId),
  );
}

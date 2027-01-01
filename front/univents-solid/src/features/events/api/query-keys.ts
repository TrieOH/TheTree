import {
  getEventBySlugQuery,
  listEventMembersQuery,
  listJoinedEventsQuery,
  listOwnedEventsQuery,
  listPublicEventsQuery,
} from "@gen/queries";

export const eventKeys = {
  all: ["univents", "events"] as const,
  lists: () => ["univents", "events"] as const,
  publicLists: () => listPublicEventsQuery().queryKey,
  /** Events the current actor owns or is a member of (admin list). */
  ownedLists: () => listOwnedEventsQuery().queryKey,
  joinedLists: () => listJoinedEventsQuery().queryKey,
  members: (eventId: string) => listEventMembersQuery(eventId).queryKey,
  catalogByEdition: (editionId: string) =>
    ["univents", "events", "catalog", editionId] as const,
  catalog: (editionId: string, authenticated: boolean) =>
    [...eventKeys.catalogByEdition(editionId), authenticated] as const,
  store: (slug: string, authenticated: boolean) =>
    ["univents", "events", "store", slug, authenticated] as const,
  details: () => getEventBySlugQuery.queryKey,
  detail: {
    publicBySlug: (slug: string) => getEventBySlugQuery(slug).queryKey,
  },
};

import {
  getActiveEditionQuery,
  listDraftEditionsQuery,
  listPastEditionsQuery,
  listPublicEditionsQuery,
  listUpcomingEditionsQuery,
} from "@gen/queries";

export const editionKeys = {
  all: ["univents", "editions"] as const,
  details: () => ["univents", "editions", "detail"] as const,
  detail: (editionId: string) => [...editionKeys.details(), editionId] as const,
  lists: () => ["univents", "editions"] as const,
  publicLists: () => listPublicEditionsQuery.queryKey,
  adminLists: () => listDraftEditionsQuery.queryKey,
  publicListByEvent: (eventId: string) =>
    listPublicEditionsQuery(eventId).queryKey,
  adminListByEvent: (eventId: string) =>
    listDraftEditionsQuery(eventId).queryKey,
  activeByEvent: (eventId: string) => getActiveEditionQuery(eventId).queryKey,
  pastByEvent: (eventId: string) => listPastEditionsQuery(eventId).queryKey,
  upcomingByEvent: (eventId: string) =>
    listUpcomingEditionsQuery(eventId).queryKey,
};

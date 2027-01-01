import {
  getOccurrenceQuery,
  listEditionOccurrencesQuery,
  listEditionProgramsQuery,
  listMyParticipationsQuery,
  listOccurrenceParticipantsQuery,
} from "@gen/queries";

export const programKeys = {
  pages: () => ["programs", "page"] as const,
  page: (slug: string, authenticated: boolean) =>
    [...programKeys.pages(), slug, authenticated] as const,
  byEdition: (editionId: string) =>
    listEditionProgramsQuery(editionId).queryKey,
  occurrences: (editionId: string) =>
    listEditionOccurrencesQuery(editionId).queryKey,
  occurrence: (occurrenceId: string) =>
    getOccurrenceQuery(occurrenceId).queryKey,
  participants: (occurrenceId: string) =>
    listOccurrenceParticipantsQuery(occurrenceId).queryKey,
  mine: (editionId: string) => listMyParticipationsQuery(editionId).queryKey,
};

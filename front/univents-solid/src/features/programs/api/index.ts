import {
  getOccurrenceQuery,
  listEditionOccurrencesQuery,
  listEditionProgramsQuery,
  listMyParticipationsQuery,
  listOccurrenceParticipantsQuery,
} from "@gen/queries";
import { selectPublicEdition } from "@/features/editions/model/public-edition";
import type {
  MyParticipation,
  MyTicket,
  Program,
  ProgramOccurrence,
} from "@trieoh/univents-api/schemas";
import { programKeys } from "./query-keys";
import { degradeTo } from "@/shared/lib/degrade";
import type { QueryClient } from "@tanstack/query-core";
import { publicEventBySlugQueryOptions } from "@/features/events/api";
import { allPublicEditionsQueryOptions } from "@/features/editions/api";
import type { EventI } from "@/features/events/model";
import type { EditionI } from "@/features/editions/model";
import { myTicketQueryOptions } from "@/features/tickets/api";
import "./upload-association";

export type ProgramPageData = {
  event: EventI;
  edition: EditionI | null;
  programs: Program[];
  occurrences: ProgramOccurrence[];
  heldTicket: MyTicket | null;
  participations: MyParticipation[];
  authenticated: boolean;
};

export const programPageQueryOptions = (
  slug: string,
  authenticated: boolean,
  client: QueryClient,
  editionId?: string,
) => ({
  queryKey: [...programKeys.page(slug, authenticated), editionId ?? null],
  queryFn: async (): Promise<ProgramPageData | null> => {
    const event = await client.query(publicEventBySlugQueryOptions(slug));
    if (!event) return null;
    const editions = await client.query(allPublicEditionsQueryOptions(event.id));
    const edition = selectPublicEdition(editions, editionId);
    if (!edition) return { event, edition: null, programs: [], occurrences: [], heldTicket: null, participations: [], authenticated };
    const [programs, occurrences, heldTicket, participations] = await Promise.all([
      client.query(programsQueryOptions(edition.id)),
      client.query(occurrencesQueryOptions(edition.id)),
      authenticated ? degradeTo(client.query(myTicketQueryOptions(edition.id)), null) : null,
      authenticated ? degradeTo(client.query(myParticipationsQueryOptions(edition.id)), []) : [],
    ]);
    return { event, edition, programs, occurrences, heldTicket, participations, authenticated };
  },
});

export const programsQueryOptions = (editionId: string) =>
  listEditionProgramsQuery(editionId);

export const occurrencesQueryOptions = (editionId: string) =>
  listEditionOccurrencesQuery(editionId);

export const occurrenceQueryOptions = (occurrenceId: string) =>
  getOccurrenceQuery(occurrenceId);

export const occurrenceParticipantsQueryOptions = (occurrenceId: string) => ({
  ...listOccurrenceParticipantsQuery(occurrenceId),
  enabled: Boolean(occurrenceId),
});

export const myParticipationsQueryOptions = (editionId: string) =>
  listMyParticipationsQuery(editionId);

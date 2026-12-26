import { orvalData, orvalItems } from "@trieoh/api-client";
import {
  getEditionAttendeeCount,
  getEditionMyTicket,
  listTicketTypes,
} from "@trieoh/univents-api";
import type {
  AttendeeCount,
  MyTicket,
  TicketType,
} from "@trieoh/univents-api/schemas";
import { ticketKeys } from "./query-keys";

export const ticketsQueryOptions = (editionId: string) => ({
  queryKey: ticketKeys.byEdition(editionId),
  queryFn: ({ signal }: { signal?: AbortSignal } = {}) =>
    listTicketTypes(editionId, { public: true, signal }).then(orvalItems<TicketType>),
});

export const allTicketsQueryOptions = ticketsQueryOptions;

export const myTicketQueryOptions = (editionId: string) => ({
  queryKey: ticketKeys.mine(editionId),
  queryFn: () =>
    getEditionMyTicket(editionId)
      .then((response) => orvalData<MyTicket | null>(response) ?? null)
      .catch(() => null),
});

export const attendeeCountQueryOptions = (editionId: string) => ({
  queryKey: ticketKeys.attendeeCount(editionId),
  queryFn: () =>
    getEditionAttendeeCount(editionId, { public: true }).then(
      orvalData<AttendeeCount>,
    ),
});

import {
  getEditionAttendeeCountQuery,
  getEditionMyTicketQuery,
  listTicketTypesQuery,
} from "@gen/queries";

export const ticketsQueryOptions = (editionId: string) =>
  listTicketTypesQuery(editionId);

export const allTicketsQueryOptions = ticketsQueryOptions;

export const myTicketQueryOptions = (editionId: string) => {
  const query = getEditionMyTicketQuery(editionId);
  return {
    queryKey: query.queryKey,
    queryFn: () =>
      query
        .queryFn()
        .then((data) => data ?? null)
        .catch(() => null),
  };
};

export const attendeeCountQueryOptions = (editionId: string) =>
  getEditionAttendeeCountQuery(editionId);

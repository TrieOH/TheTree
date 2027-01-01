import {
  getEditionAttendeeCountQuery,
  getEditionMyTicketQuery,
  listTicketTypesQuery,
} from "@gen/queries";

export const ticketKeys = {
  byEdition: (editionId: string) => listTicketTypesQuery(editionId).queryKey,
  mine: (editionId: string) => getEditionMyTicketQuery(editionId).queryKey,
  attendeeCount: (editionId: string) =>
    getEditionAttendeeCountQuery(editionId).queryKey,
};

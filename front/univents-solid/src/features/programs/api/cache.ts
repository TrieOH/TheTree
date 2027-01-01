import type { QueryClient } from "@tanstack/query-core";
import type { OccurrenceI, ProgramI } from "../model";
import type { ProgramPageData } from "./index";
import { programKeys } from "./query-keys";

function editionPages(editionId: string) {
  return {
    queryKey: programKeys.pages(),
    predicate: (query: { state: { data: unknown } }) => {
      const page = query.state.data as ProgramPageData | null | undefined;
      return page?.edition?.id === editionId;
    },
  };
}

export function invalidateParticipationCache(client: QueryClient, editionId: string) {
  void client.invalidateQueries({ queryKey: programKeys.mine(editionId) });
  void client.invalidateQueries(editionPages(editionId));
}

// Keep the API's ordering and never turn a missing list into a one-item list.
function updateList<T extends ProgramI | OccurrenceI>(
  items: T[],
  saved: T,
  date: (item: T) => string,
) {
  const next = items.filter((item) => item.id !== saved.id);
  if (saved.deleted_at) return next;
  const time = Date.parse(date(saved));
  const index = next.findIndex((item) => Date.parse(date(item)) > time);
  next.splice(index < 0 ? next.length : index, 0, saved);
  return next;
}

async function syncList<T>(
  client: QueryClient,
  queryKey: readonly unknown[],
  update: (items: T[]) => T[],
) {
  if (!client.getQueryData(queryKey)) {
    return client.invalidateQueries({ queryKey, exact: true });
  }
  await client.cancelQueries({ queryKey, exact: true });
  client.setQueryData<T[]>(queryKey, (items) => items && update(items));
}

export async function syncProgram(client: QueryClient, program: ProgramI) {
  const update = (items: ProgramI[]) => updateList(items, program, (item) => item.created_at);
  await syncList(client, programKeys.byEdition(program.edition_id), update);
  client.setQueriesData<ProgramPageData>(editionPages(program.edition_id), (page) =>
    page && { ...page, programs: update(page.programs) },
  );
}

export async function syncOccurrence(client: QueryClient, occurrence: OccurrenceI) {
  const update = (items: OccurrenceI[]) => updateList(items, occurrence, (item) => item.starts_at);
  const detail = programKeys.occurrence(occurrence.id);
  await Promise.all([
    client.cancelQueries({ queryKey: detail, exact: true }),
    syncList(client, programKeys.occurrences(occurrence.edition_id), update),
  ]);
  if (occurrence.deleted_at) client.removeQueries({ queryKey: detail, exact: true });
  else client.setQueryData(detail, occurrence);

  client.setQueriesData<ProgramPageData>(editionPages(occurrence.edition_id), (page) =>
    page && { ...page, occurrences: update(page.occurrences) },
  );
}

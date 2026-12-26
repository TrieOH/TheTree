import { QueryClient } from "@tanstack/query-core";
import { afterEach, expect, it, vi } from "vitest";
import { invalidateParticipationCache, syncOccurrence, syncProgram } from "@/features/programs/api/cache";
import { programKeys } from "@/features/programs/api/query-keys";
import type { OccurrenceI, ProgramI } from "@/features/programs/model";

const client = new QueryClient();
const page = [...programKeys.page("slug", true), null];
const other = [...programKeys.page("slug", true), "other"];
const times = programKeys.occurrences("ed");
const programs = programKeys.byEdition("ed");
const occurrence = { id: "a", edition_id: "ed", starts_at: "2026-01-02" } as OccurrenceI;
const program = { id: "p", edition_id: "ed", created_at: "2026-01-01" } as ProgramI;

afterEach(() => {
  client.clear();
  vi.restoreAllMocks();
});

it("keeps the schedule, detail and selected edition in sync without reloading", async () => {
  const later = { ...occurrence, id: "b", starts_at: "2026-01-03" };
  client.setQueryData(times, [later]);
  client.setQueryData(page, { edition: { id: "ed" }, occurrences: [later] });
  client.setQueryData(other, { edition: { id: "other" }, occurrences: [] });
  const refetch = vi.spyOn(client, "invalidateQueries");
  await syncOccurrence(client, occurrence);
  expect(client.getQueryData(times)).toEqual([occurrence, later]);
  const update = { ...occurrence, starts_at: "2026-01-04" };
  await syncOccurrence(client, update);
  expect(client.getQueryData(times)).toEqual([later, update]);
  expect(client.getQueryData(page)).toMatchObject({ occurrences: [later, update] });
  expect(client.getQueryData(other)).toMatchObject({ occurrences: [] });
  expect(client.getQueryData(programKeys.occurrence("a"))).toEqual(update);
  await syncOccurrence(client, { ...update, deleted_at: "2026-01-05" });
  expect(client.getQueryData(times)).toEqual([later]);
  expect(client.getQueryData(programKeys.occurrence("a"))).toBeUndefined();
  expect(refetch).not.toHaveBeenCalled();
});

it("does not seed an incomplete list, duplicate a program or restore an old response", async () => {
  await syncProgram(client, program);
  expect(client.getQueryData(programs)).toBeUndefined();
  client.setQueryData(programs, [program]);
  const old = Promise.withResolvers<ProgramI[]>();
  const request = client.fetchQuery({ queryKey: programs, queryFn: () => old.promise }).catch(() => {});
  const edited = { ...program, banner_url: "new" };
  await syncProgram(client, edited);
  old.resolve([program]);
  await request;
  expect(client.getQueryData(programs)).toEqual([edited]);
  await syncProgram(client, { ...edited, deleted_at: "2026-01-05" });
  expect(client.getQueryData(programs)).toEqual([]);
});

it("limits participation refreshes to the affected edition", () => {
  client.setQueryData(page, { edition: { id: "ed" } });
  client.setQueryData(other, { edition: { id: "other" } });
  invalidateParticipationCache(client, "ed");
  expect(client.getQueryState(page)?.isInvalidated).toBe(true);
  expect(client.getQueryState(other)?.isInvalidated).toBe(false);
});

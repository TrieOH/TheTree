import type { Actor } from "@trieoh/identityx-api/schemas";
import { projectProfilesBatchQueryOptions } from "@/features/profiles/api/schema";
import { appQueryClient } from "@/shared/lib/query-client";
import { loadQueries } from "@/shared/lib/route-data";
import { humanActorIds } from "../model/actor";
import { projectActorsQueryOptions } from "./index";

/** A project's actors, with the names and photos people chose. */
export async function loadProjectActors(projectId: string) {
  const actors = projectActorsQueryOptions(projectId);
  await loadQueries(appQueryClient, [actors]);
  const ids = humanActorIds(
    appQueryClient.getQueryData<Actor[]>(actors.queryKey),
  );
  if (ids.length > 0)
    await loadQueries(appQueryClient, [
      projectProfilesBatchQueryOptions(projectId, ids),
    ]);
}

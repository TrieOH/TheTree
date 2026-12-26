import { batchGetPlatformProfiles, batchGetProjectProfiles } from "@trieoh/identityx-api";
import type { ActorProfile } from "@trieoh/identityx-api/schemas";
import { profileKeys } from "./query-keys";

const batchSize = 200;

function profileBatch(actorIds: readonly string[], projectId?: string) {
  const ids = [...new Set(actorIds.filter(Boolean))].sort();
  const queryKey = projectId === undefined
    ? profileKeys.batch(ids)
    : profileKeys.projectBatch(projectId, ids);

  async function queryFn({ signal }: { signal: AbortSignal }) {
    const profiles: Record<string, ActorProfile> = {};
    for (let start = 0; start < ids.length; start += batchSize) {
      const body = { actor_ids: ids.slice(start, start + batchSize) };
      const result = projectId === undefined
        ? await batchGetPlatformProfiles(body, { signal })
        : await batchGetProjectProfiles(projectId, body, { signal });
      if (result.status !== 200) continue;
      for (const profile of result.data.items) profiles[profile.actor_id] = profile;
    }
    return profiles;
  }

  return { queryKey, queryFn };
}

export function actorProfilesQueryOptions(actorIds: readonly string[]) {
  return { ...profileBatch(actorIds), staleTime: 10 * 60 * 1000 };
}

export function projectProfilesBatchQueryOptions(projectId: string, actorIds: readonly string[]) {
  return profileBatch(actorIds, projectId);
}

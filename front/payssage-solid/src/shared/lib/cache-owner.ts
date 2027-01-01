import { appQueryClient } from "./query-client";

let owner: string | undefined;

/**
 * The keys of the cache don't say whose it is, so it is emptied when another
 * person comes in. Signing out empties it too, but a session can also just end.
 */
export function keepCacheOf(actorId: string | undefined) {
  if (owner !== undefined && owner !== actorId) appQueryClient.clear();
  owner = actorId;
}

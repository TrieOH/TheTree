import { queryOptions } from "@tanstack/react-query";
import { createClientOnlyFn } from "@tanstack/react-start";
import { orvalData, orvalItems } from "@trieoh/api-client";
import { createActor, listActors } from "@trieoh/identityx-api";
import type { ActorCreateI, ActorI } from "../model";

/**
 * Creates a new actor in the specified project.
 * @param project_id - The ID of the project to create the actor in.
 * @param actor - The actor data to create.
 * @returns A promise that resolves to the created ActorI object.
 */
export const createActorFn = createClientOnlyFn(
  async (project_id: string, actor: ActorCreateI) =>
    createActor(project_id, actor).then(orvalData<ActorI>),
);

/**
 * Fetches all actors of a project. Organization projects use the same
 * route: IdentityX finds the project's organization itself.
 * @param project_id - The project ID to fetch actors for.
 * @returns A promise that resolves to an array of ActorI objects.
 */
export const getActorsFn = createClientOnlyFn(async (project_id: string) =>
  listActors(project_id).then(orvalItems<ActorI>),
);

/**
 * Query options for fetching actors, compatible with React Query's useQuery hook.
 * @param project_id - The project ID to fetch actors for.
 * @returns An object containing the query key and query function for fetching actors.
 */
export const allActorsQueryOptions = (project_id: string) => {
  return queryOptions({
    queryKey: ["projects", project_id, "actors"],
    queryFn: () => getActorsFn(project_id),
  });
};

import type { Actor, ActorProfile } from "@trieoh/identityx-api/schemas";

export const shortId = (id: string) => `${id.slice(0, 8)}…${id.slice(-4)}`;

/** The actors who are people: the ones that can have a profile. */
export const humanActorIds = (actors: Actor[] = []) =>
  actors.filter((actor) => actor.type === "human").map((actor) => actor.id);

/** The best name there is for an actor: handle, given name, email, then id. */
export function actorName(actor: Actor, profile?: ActorProfile | null): string {
  const given = actor.metadata?.name;
  return (
    profile?.handle?.trim() ||
    (typeof given === "string" ? given.trim() : "") ||
    actor.email ||
    actor.id
  );
}

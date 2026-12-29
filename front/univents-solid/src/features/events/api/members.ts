import { orvalItems } from "@trieoh/api-client";
import { listEventMembers } from "@trieoh/univents-api";
import type { QueryClient } from "@trieoh/front-core-solid";

import type { EventMemberRole, EventMemberWithEmailI } from "../model/member";
import type { ActorRecord } from "./actor-emails-handler";
import { eventKeys } from "./query-keys";
import { prefetchQuery } from "@/shared/lib/route-data";

export type { EventMemberRole, EventMemberWithEmailI };

export interface AddEventMemberInput {
  eventId: string;
  email: string;
  role: EventMemberRole;
}

export interface RemoveEventMemberInput {
  eventId: string;
  userId: string;
}

export const getEventMembersFn = async (eventId: string): Promise<EventMemberWithEmailI[]> => {
  return listEventMembers(eventId).then(orvalItems<EventMemberWithEmailI>);
};

export const allEventMembersQueryOptions = (eventId: string) => ({
  queryKey: eventKeys.members(eventId),
  queryFn: () => getEventMembersFn(eventId),
});

export const fetchActorEmails = async (eventId: string): Promise<Record<string, ActorRecord>> => {
  try {
    const res = await fetch("/api/actors/emails", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ eventId }),
    });
    if (!res.ok) return {};
    return (await res.json()) as Record<string, ActorRecord>;
  } catch (err) {
    console.warn("[actor-emails] failed to fetch actor emails", err);
    return {};
  }
};

/** The Worker finds the members itself; their IDs are in the key so a new member refetches. */
export const actorEmailsQueryOptions = (eventId: string, actorIds: string[]) => ({
  queryKey: ["actor-emails", eventId, ...[...new Set(actorIds)].sort()] as const,
  queryFn: () => fetchActorEmails(eventId),
  enabled: actorIds.length > 0,
  staleTime: 5 * 60 * 1000,
  gcTime: 15 * 60 * 1000,
});

/** Load the list and its identity details before displaying member cards. */
export async function prefetchEventMembers(client: QueryClient, eventId: string) {
  const options = allEventMembersQueryOptions(eventId);
  await prefetchQuery(client, options);
  const members = client.getQueryData<EventMemberWithEmailI[]>(options.queryKey);
  if (members?.length) {
    await prefetchQuery(
      client,
      actorEmailsQueryOptions(eventId, members.map((member) => member.user_id)),
    );
  }
}

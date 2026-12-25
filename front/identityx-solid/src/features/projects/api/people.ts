import { getProfileByHandle } from "@trieoh/identityx-api";
import { useQuery } from "@trieoh/front-core-solid";
import { createMemo, createSignal, onCleanup } from "solid-js";
import { httpStatus } from "@/features/admin/shell/errors";
import {
  actorProfilesQueryOptions,
  profileDisplayName,
} from "@/features/profiles/api";
import { handlePattern } from "@/features/profiles/api/handle";
import { projectProfilesBatchQueryOptions } from "@/features/profiles/api/schema";
import type { Person } from "@/features/profiles/ui/PersonSelect";
import { appQueryClient } from "@/shared/lib/query-client";
import { actorName, shortId } from "../model/actor";
import { projectActorsQueryOptions } from "./index";

const UUID =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** The people who signed up to a project, with the names and photos they chose. */
export function useProjectUsers(projectId: () => string) {
  const query = useQuery(() => projectActorsQueryOptions(projectId()));
  const users = createMemo(() =>
    (query().data ?? []).filter(
      (actor) => actor.type === "human" && !actor.deleted_at,
    ),
  );
  const profiles = useQuery(() => ({
    ...projectProfilesBatchQueryOptions(
      projectId(),
      users().map((actor) => actor.id),
    ),
    enabled: users().length > 0,
  }));
  const people = createMemo((): Person[] =>
    users().map((actor) => {
      const profile = profiles().data?.[actor.id];
      return {
        id: actor.id,
        name: actorName(actor, profile),
        email: actor.email,
        photo: profile?.pfp_url,
      };
    }),
  );
  return { query, people };
}

async function findAccount(
  text: string,
  signal: AbortSignal,
): Promise<Person | null> {
  if (UUID.test(text)) {
    const id = text.toLowerCase();
    const profiles = await appQueryClient
      .query(actorProfilesQueryOptions([id]))
      .catch(() => undefined);
    const profile = profiles?.[id];
    return {
      id,
      name:
        profile?.handle?.trim() ||
        (profileDisplayName(profile) ?? `Account ${shortId(id)}`),
      photo: profile?.pfp_url,
    };
  }
  try {
    const result = await getProfileByHandle(text, undefined, { signal });
    const profile = result.status === 200 ? result.data : undefined;
    if (!profile?.actor_id) return null;
    return {
      id: profile.actor_id,
      name: profile.handle?.trim() || text,
      photo: profile.pfp_url,
    };
  } catch (error) {
    if (httpStatus(error) === 404) return null;
    throw error;
  }
}

/** Finds one IdentityX account by its exact @handle or ID, as the person types. */
export function useAccountLookup() {
  const [text, setText] = createSignal("");
  const [waiting, setWaiting] = createSignal(false);
  let timer: ReturnType<typeof setTimeout> | undefined;
  onCleanup(() => clearTimeout(timer));

  const search = (typed: string) => {
    clearTimeout(timer);
    const next = typed.trim().replace(/^@/, "").toLowerCase();
    const valid = UUID.test(next) || handlePattern.test(next);
    setWaiting(valid);
    timer = setTimeout(() => {
      setText(valid ? next : "");
      setWaiting(false);
    }, 300);
  };
  const query = useQuery(() => ({
    queryKey: ["account-lookup", text()] as const,
    enabled: text() !== "",
    retry: false,
    queryFn: ({ signal }: { signal: AbortSignal }) =>
      findAccount(text(), signal),
  }));
  const searching = () => waiting() || query().isFetching;
  return { search, searching, query };
}

import { useQuery } from "@trieoh/front-core-solid";
import { createMemo } from "solid-js";
import { PEOPLE_PATH, peopleOf, type Account } from "../model/people";
import { membersQuery } from ".";
import { peopleKey } from "./query-keys";

async function askPeople(organizationId: string, signal: AbortSignal) {
  const answer = await fetch(PEOPLE_PATH, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ organization_id: organizationId }),
    signal,
  });
  if (!answer.ok)
    throw Object.assign(new Error("People not loaded"), {
      code: answer.status,
    });
  const { items }: { items: Account[] } = await answer.json();
  return items;
}

/** The team of an organization, with names and photos once they arrive. */
export function usePeople(org: () => string | null) {
  const members = useQuery(() => ({
    ...membersQuery(org() ?? ""),
    enabled: Boolean(org()),
  }));
  const ids = () => (members().data ?? []).map((member) => member.member_id);
  const accounts = useQuery(() => ({
    queryKey: peopleKey(org() ?? "", ids()),
    queryFn: ({ signal }: { signal: AbortSignal }) =>
      askPeople(org() ?? "", signal),
    enabled: ids().length > 0,
  }));
  return {
    /** Without the names, there is still the ID of each one. */
    people: createMemo(() => peopleOf(members().data ?? [], accounts().data)),
    loading: () => members().isLoading || accounts().isLoading,
    /** The names didn't come. */
    failed: () => accounts().isError,
    retry: () => void accounts().refetch(),
  };
}

import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useQueryClient } from "@trieoh/front-core-solid";
import { editList, type Edit } from "./cached-list";

/** What a change does to what is already on the pages. */
export function useCache() {
  const client = useQueryClient();
  const { auth } = useAuth();
  return {
    client,
    actorId: () => auth.profile()?.id,
    edit: <T>(queryKey: readonly unknown[], change: Edit<T>) =>
      editList(client, queryKey, change),
    /** Asks again for what only the API knows, now or when it is next shown. */
    refresh: (...keys: (readonly unknown[])[]) =>
      Promise.all(
        keys.map((queryKey) => client.invalidateQueries({ queryKey })),
      ),
  };
}

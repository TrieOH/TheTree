import { useQueryClient } from "@trieoh/front-core-solid";
import { editList, type Edit } from "./cached-list";
import type { Read } from "./queries";

/** What a change does to what is already on the pages. */
export function useCache() {
  const client = useQueryClient();
  return {
    client,
    edit: <T>({ queryKey }: Read<T[]>, change: Edit<T>) =>
      editList(client, queryKey, change),
    /** Asks again for what only the API knows, now or when it is next shown. */
    refresh: (
      ...old: { readonly queryKey: readonly unknown[]; exact?: boolean }[]
    ) =>
      Promise.all(
        old.map(({ queryKey, exact }) =>
          client.invalidateQueries({ queryKey, exact }),
        ),
      ),
  };
}

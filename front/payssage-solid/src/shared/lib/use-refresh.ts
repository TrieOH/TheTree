import { useQueryClient } from "@trieoh/front-core-solid";

/**
 * Asks again for what only the API knows, now or when it is next shown. For
 * what a write's own `refresh` can't do: wait for the answer, or run when it
 * fails.
 */
export function useRefresh() {
  const client = useQueryClient();
  return (
    ...old: { readonly queryKey: readonly unknown[]; exact?: boolean }[]
  ) =>
    Promise.all(
      old.map(({ queryKey, exact }) =>
        client.invalidateQueries({ queryKey, exact }),
      ),
    );
}

import type { QueryClient } from "@trieoh/front-core-solid";

const LOADER_WAIT_MS = 250;

type Options = Parameters<QueryClient["query"]>[0];

const noop = () => undefined;

const delay = (ms: number) =>
  new Promise<void>((resolve) => setTimeout(resolve, ms));

export function prefetchQuery(
  client: QueryClient,
  options: Options,
): Promise<void> {
  return client.query(options).then(noop, noop);
}

/**
 * Loader-side data fetching (same pattern as univents-solid):
 * - cached data is used immediately and revalidated in the background;
 * - otherwise starts the request and waits up to LOADER_WAIT_MS so healthy
 *   APIs paint directly with content and zero skeleton/blank flicker.
 */
export function warmQueries(
  client: QueryClient,
  queries: readonly Options[],
  waitMs: number = LOADER_WAIT_MS,
): Promise<void> {
  const inFlight: Promise<unknown>[] = [];

  for (const options of queries) {
    const request = prefetchQuery(client, options);
    if (client.getQueryData(options.queryKey) === undefined) {
      inFlight.push(request);
    }
  }

  if (inFlight.length === 0) return Promise.resolve();
  return Promise.race([Promise.all(inFlight).then(noop), delay(waitMs)]);
}

export const warmQuery = (
  client: QueryClient,
  options: Options,
  waitMs?: number,
) => warmQueries(client, [options], waitMs);

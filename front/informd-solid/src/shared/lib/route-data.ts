import type { QueryClient } from "@trieoh/front-core-solid";

/**
 * How long a route transition may wait for data before rendering anyway. Long
 * enough that a healthy API answers inside it (so the page paints with content
 * and no skeleton flash), short enough that a slow one never holds navigation.
 */
const LOADER_WAIT_MS = 250;

type Options = Parameters<QueryClient["query"]>[0];

const noop = () => undefined;

/**
 * Warms the cache for a query: resolves once the request settles, and never
 * rejects (a failure just leaves the query in its error state for the page to
 * show). `queryClient.prefetchQuery` is deprecated in favour of `query`.
 */
export function prefetchQuery(client: QueryClient, options: Options): Promise<void> {
  return client.query(options).then(noop, noop);
}

const delay = (ms: number) =>
  new Promise<void>((resolve) => setTimeout(resolve, ms));

/**
 * Loader-side data fetching that never blocks navigation for long and never
 * fails the route.
 *
 *  - cached data (even stale) is used as is, and revalidated in the background;
 *  - otherwise the request is started and given {@link LOADER_WAIT_MS} to land.
 *    Whatever happens after that, the page renders and reads the query itself.
 *
 * A loader that `await`s `prefetchQuery` instead holds the previous page on
 * screen for as long as the API takes, then flashes the pending spinner.
 */
export function warmQueries(
  client: QueryClient,
  queries: readonly Options[],
  waitMs: number = LOADER_WAIT_MS,
): Promise<void> {
  const inFlight: Promise<unknown>[] = [];

  for (const options of queries) {
    // `prefetchQuery` never rejects, and resolves at once for fresh data.
    const request = prefetchQuery(client, options);
    if (client.getQueryData(options.queryKey) === undefined) inFlight.push(request);
  }

  if (inFlight.length === 0) return Promise.resolve();
  return Promise.race([Promise.all(inFlight).then(() => undefined), delay(waitMs)]);
}

/**
 * The same bound for loaders that chain requests (a list, then the details of
 * each item), where the chain can't be expressed as independent queries.
 * The work keeps running after the bound; it only stops the navigation waiting.
 */
export function boundLoader(
  work: Promise<unknown>,
  waitMs: number = LOADER_WAIT_MS,
): Promise<void> {
  return Promise.race([
    work.then(() => undefined, () => undefined),
    delay(waitMs),
  ]);
}

export const warmQuery = (
  client: QueryClient,
  options: Options,
  waitMs?: number,
) => warmQueries(client, [options], waitMs);

/**
 * Reads a query for a guard: the cached value if there is one (refreshed in
 * the background), otherwise waits up to `waitMs` for the network. Resolves to
 * `undefined` when the answer is unknown — never rejects, so a guard can decide
 * to fail open instead of taking the app down with the API.
 */
export async function peekQuery<T>(
  client: QueryClient,
  options: Options & { queryKey: readonly unknown[] },
  waitMs: number = LOADER_WAIT_MS,
): Promise<T | undefined> {
  const cached = client.getQueryData<T>(options.queryKey);
  if (cached !== undefined) {
    void prefetchQuery(client, options);
    return cached;
  }

  await Promise.race([prefetchQuery(client, options), delay(waitMs)]);
  return client.getQueryData<T>(options.queryKey);
}

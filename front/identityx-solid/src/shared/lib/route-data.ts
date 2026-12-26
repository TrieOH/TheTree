import * as Predicate from "effect/Predicate";
import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import type { QueryClient } from "@trieoh/front-core-solid";
import { preloadImage } from "@trieoh/ui-solid";

/**
 * Longest a click may wait for data before the page opens anyway. Under a tenth
 * of a second still feels immediate, and is enough for a healthy API to answer.
 */
const LOADER_WAIT_MS = 80;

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

/** Pictures looked for in one answer: about what fits on a first screen. */
const PICTURES_LIMIT = 24;

function picturesIn(data: unknown): string[] {
  if (!Predicate.isObjectOrArray(data)) return [];
  const found = new Set<string>();
  function collect(record: unknown) {
    if (!Predicate.isObject(record)) return;
    const path = record.pfp_url || record.logo_url;
    if (Predicate.isString(path)) found.add(resolveStorageUrl(path));
  }

  // Stop at the first screen without copying or scanning the rest of a long list.
  if (Array.isArray(data)) {
    for (const record of data) {
      collect(record);
      if (found.size >= PICTURES_LIMIT) break;
    }
  } else {
    collect(data);
    for (const key in data) {
      if (Object.hasOwn(data, key)) collect(data[key]);
      if (found.size >= PICTURES_LIMIT) break;
    }
  }
  return [...found];
}

/**
 * Loads queries and the pictures in their answers. Data already in the cache is
 * used as it is, and revalidated in the background. Never rejects.
 */
export async function loadQueries(
  client: QueryClient,
  queries: readonly Options[],
): Promise<void> {
  await Promise.all(
    queries.map(async (options) => {
      const request = prefetchQuery(client, options);
      if (client.getQueryData(options.queryKey) === undefined) await request;
      const data = client.getQueryData(options.queryKey);
      await Promise.all(picturesIn(data).map(preloadImage));
    }),
  );
}

/**
 * Holds a page for its data, but only for as long as nobody notices: healthy
 * APIs paint directly with content, and slower ones show the skeleton.
 */
export function briefly(
  work: Promise<unknown>,
  waitMs: number = LOADER_WAIT_MS,
): Promise<void> {
  return Promise.race([work.then(noop, noop), delay(waitMs)]);
}

export const warmQueries = (
  client: QueryClient,
  queries: readonly Options[],
  waitMs?: number,
) => briefly(loadQueries(client, queries), waitMs);

export const warmQuery = (
  client: QueryClient,
  options: Options,
  waitMs?: number,
) => warmQueries(client, [options], waitMs);

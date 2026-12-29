import type { QueryClient } from "@trieoh/front-core-solid";

export type QueryOptions = Parameters<QueryClient["query"]>[0];

const noop = () => undefined;

/** Never rejects: a failure is for the page to show. */
export const prefetchQuery = (client: QueryClient, options: QueryOptions) =>
  client.query(options).then(noop, noop);

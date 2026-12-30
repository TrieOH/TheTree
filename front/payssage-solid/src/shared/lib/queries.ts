import {
  listMyAuditLogQuery,
  listOrganizationAuditLogQuery,
  listWalletAuditLogQuery,
} from "@gen/queries";

/** What a generated query gives: its key, and how to ask for it. */
export interface Read<T> {
  readonly queryKey: readonly unknown[];
  queryFn: () => Promise<T>;
}
/** For a query that joins several requests, which has to stop between them. */
export type Signal = { signal: AbortSignal };

const nothing = {
  invalidateQueries: () => undefined,
  setQueriesData: () => undefined,
};
/**
 * Does a generated write without its refresh, which asks for the whole feature
 * again. Whoever sends it puts the answer in the cache, or says what is old.
 */
export const send = <V, T>(
  write: (
    client: typeof nothing,
    options: { refresh: false },
  ) => { mutationFn: (input: V) => Promise<T> },
  input: V,
) => write(nothing, { refresh: false }).mutationFn(input);

/** For what someone decides by: asked for again every time it is opened. */
export const everyTime = { staleTime: 0, gcTime: 0 };

/** Everything of the feature a query is in. */
export const featureOf = ({ queryKey }: Pick<Read<unknown>, "queryKey">) => ({
  queryKey: queryKey.slice(0, 2),
});

/** Every audit log. Whatever is done in the console goes to one of them. */
export const auditLog = [
  listMyAuditLogQuery,
  listOrganizationAuditLogQuery,
  listWalletAuditLogQuery,
];

import {
  listMyAuditLogQuery,
  listOrganizationAuditLogQuery,
  listWalletAuditLogQuery,
} from "@gen/queries";

/** What ends a request nobody waits for anymore. */
export type Signal = { signal?: AbortSignal };

const nothing = {
  invalidateQueries: () => undefined,
  setQueriesData: () => undefined,
};
/**
 * Does a generated write that changes nothing loaded, or whose page says what
 * is old by itself.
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
export const featureOf = ({
  queryKey,
}: {
  readonly queryKey: readonly unknown[];
}) => ({
  queryKey: queryKey.slice(0, 2),
});

/** Every audit log. Whatever is done in the console goes to one of them. */
export const auditLog = [
  listMyAuditLogQuery,
  listOrganizationAuditLogQuery,
  listWalletAuditLogQuery,
];

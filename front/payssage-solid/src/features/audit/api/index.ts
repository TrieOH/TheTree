import {
  listMyAuditLogQuery,
  listOrganizationAuditLogQuery,
  listWalletAuditLogQuery,
} from "@gen/queries";
import type {
  AuditEntry,
  ListWalletAuditLogParams,
} from "@trieoh/payssage-api/schemas";
import { useQuery } from "@trieoh/front-core-solid";
import { readNewest } from "@/features/transactions/model/report-pages";
import type { Signal } from "@/shared/lib/queries";
import { LIVE } from "@/shared/lib/query-client";
import type { auditFilters, AuditSource } from "../model/audit";

type Filters = ReturnType<typeof auditFilters>;
interface AuditLog {
  /** The newest first. */
  items: AuditEntry[];
  /** False when there were older ones that didn't fit. */
  complete: boolean;
}

const PAGE = 200;
/** The API can't search or sort, so that is done here and there has to be an end. */
export const AUDIT_LIMIT = 1_000;

function pageQuery(source: AuditSource, params: ListWalletAuditLogParams) {
  if (source.kind === "wallet")
    return listWalletAuditLogQuery(source.id, params);
  if (source.kind === "organization")
    return listOrganizationAuditLogQuery(source.id, params);
  return listMyAuditLogQuery(params);
}

/** The pages of the log, joined. */
export const auditQuery = (source: AuditSource, filters: Filters) => ({
  queryKey: [...pageQuery(source, filters).queryKey, "newest"],
  // What is done here is seen at once, and what the others do soon after.
  staleTime: LIVE,
  queryFn: ({ signal }: Signal): Promise<AuditLog> =>
    readNewest([filters], AUDIT_LIMIT, (_, cursor) => {
      signal.throwIfAborted();
      return pageQuery(source, { ...filters, cursor, limit: PAGE }).queryFn();
    }),
});
export const useAuditLog = (source: AuditSource, filters: () => Filters) =>
  useQuery(() => ({
    ...auditQuery(source, filters()),
    placeholderData: (previous: AuditLog | undefined) => previous,
  }));

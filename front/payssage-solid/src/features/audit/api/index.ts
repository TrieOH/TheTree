import {
  listMyAuditLog,
  listOrganizationAuditLog,
  listWalletAuditLog,
} from "@trieoh/payssage-api";
import type {
  AuditEntry,
  ListWalletAuditLogParams,
} from "@trieoh/payssage-api/schemas";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useQuery } from "@trieoh/front-core-solid";
import { readNewest } from "@/features/transactions/model/report-pages";
import { dataOf, type Signal } from "@/shared/lib/api-response";
import { LIVE } from "@/shared/lib/query-client";
import { auditKeys } from "@/shared/lib/query-keys";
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

function readPage(
  source: AuditSource,
  params: ListWalletAuditLogParams,
  options: { signal: AbortSignal },
) {
  if (source.kind === "wallet")
    return dataOf(listWalletAuditLog(source.id, params, options));
  if (source.kind === "organization")
    return dataOf(listOrganizationAuditLog(source.id, params, options));
  return dataOf(listMyAuditLog(params, options));
}

export function auditQuery(
  actorId: string | undefined,
  source: AuditSource,
  filters: Filters,
) {
  return {
    queryKey: auditKeys.list(actorId, source.id, source.kind, filters),
    // What is done here is seen at once, and what the others do soon after.
    staleTime: LIVE,
    queryFn: ({ signal }: Signal): Promise<AuditLog> =>
      readNewest([filters], AUDIT_LIMIT, (_, cursor) =>
        readPage(source, { ...filters, cursor, limit: PAGE }, { signal }),
      ),
  };
}
export function useAuditLog(source: AuditSource, filters: () => Filters) {
  const { auth } = useAuth();
  return useQuery(() => ({
    ...auditQuery(auth.profile()?.id, source, filters()),
    placeholderData: (previous: AuditLog | undefined) => previous,
  }));
}

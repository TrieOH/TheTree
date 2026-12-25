import { listMyAuditLog, listProjectAuditLog } from "@trieoh/identityx-api";
import type { AuditAction } from "@trieoh/identityx-api/schemas";
import type { AuditLogPageResult } from "../ui/AuditLogSection";
import { auditKeys } from "./query-keys";

export { auditKeys };

export async function fetchMyAuditLog(params: {
  action?: AuditAction;
  cursor?: string;
}): Promise<AuditLogPageResult> {
  const res = await listMyAuditLog(params);
  return res.status === 200
    ? { items: res.data.items, next_cursor: res.data.next_cursor }
    : { items: [] };
}

export function createProjectAuditLogFetcher(projectId: string) {
  return async (params: {
    action?: AuditAction;
    cursor?: string;
  }): Promise<AuditLogPageResult> => {
    const res = await listProjectAuditLog(projectId, params);
    return res.status === 200
      ? { items: res.data.items, next_cursor: res.data.next_cursor }
      : { items: [] };
  };
}

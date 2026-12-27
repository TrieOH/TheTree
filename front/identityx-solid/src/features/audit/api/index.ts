import {
  listMyAuditLog,
  listOrganizationAuditLog,
  listProjectAuditLog,
} from "@trieoh/identityx-api";
import type { AuditAction, AuditEntryList } from "@trieoh/identityx-api/schemas";
import { assertDataResponse } from "@/shared/lib/api-response";

export { auditKeys } from "./query-keys";

export type AuditLogFetcher = (params: {
  action?: AuditAction;
  cursor?: string;
}) => Promise<AuditEntryList>;

export const fetchMyAuditLog: AuditLogFetcher = async (params) => {
  const response = await listMyAuditLog(params);
  assertDataResponse(response);
  return response.data;
};

export function createProjectAuditLogFetcher(projectId: string): AuditLogFetcher {
  return async (params) => {
    const response = await listProjectAuditLog(projectId, params);
    assertDataResponse(response);
    return response.data;
  };
}

export function createOrganizationAuditLogFetcher(organizationId: string): AuditLogFetcher {
  return async (params) => {
    const response = await listOrganizationAuditLog(organizationId, params);
    assertDataResponse(response);
    return response.data;
  };
}

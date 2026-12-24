import { assertDataResponse } from "@/shared/lib/api-response";
import {
  getProjectLegalDocument,
  getProjectLegalStats,
  listProjectLegalAcceptances,
} from "@trieoh/identityx-api";
import type {
  LegalAcceptance,
  LegalDocument,
  LegalStats,
} from "@trieoh/identityx-api/schemas";
import { httpStatus } from "@/features/admin/shell/errors";
import { tosKeys } from "./query-keys";

export { tosKeys };

export function projectTosQueryOptions(projectId: string) {
  return {
    queryKey: tosKeys.project(projectId),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<LegalDocument | null> => {
      try {
        const res = await getProjectLegalDocument(projectId, "terms", {
          signal,
        });
        if (res.status === 200) return res.data;
        return null;
      } catch (err) {
        if (httpStatus(err) === 404) return null;
        throw err;
      }
    },
  };
}

export function projectTosStatsQueryOptions(projectId: string) {
  return {
    queryKey: tosKeys.stats(projectId),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<LegalStats> => {
      const res = await getProjectLegalStats(projectId, "terms", { signal });
      assertDataResponse(res);
      return res.data;
    },
  };
}

export function projectTosAcceptancesQueryOptions(projectId: string) {
  return {
    queryKey: tosKeys.acceptances(projectId),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<LegalAcceptance[]> => {
      const res = await listProjectLegalAcceptances(projectId, "terms", {
        signal,
      });
      assertDataResponse(res);
      return res.data.items;
    },
  };
}
